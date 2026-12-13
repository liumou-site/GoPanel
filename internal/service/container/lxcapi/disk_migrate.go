// disk_migrate.go LXC 目录型 rootfs 迁移与 loop 镜像扩容。
package lxcapi

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func migrateDirToLoop(info DiskInfo, target int64) (string, error) {
	stageBase := filepath.Join(lxcPath(), `.gopanel-resize`)
	if err := os.MkdirAll(stageBase, 0o700); err != nil { // #nosec G301 -- LXC 私有暂存目录。
		return ``, fmt.Errorf(`创建扩容暂存目录失败: %w`, err)
	}
	stageName := fmt.Sprintf(`resize-%d`, time.Now().UnixNano())
	stageDir := filepath.Join(stageBase, stageName)
	// lxc-copy 的 -L 对 loop 后端同样生效：直接按目标容量创建镜像，
	// 避免默认 1GiB 镜像装不下已有 rootfs。
	sizeGiB := (target + (1 << 30) - 1) >> 30
	sizeArg := fmt.Sprintf(`%dG`, sizeGiB)
	if _, err := runLXCTimeout(`copy`, diskCopyTimeout,
		`-n`, info.Name, `-N`, stageName, `-p`, stageBase, `-B`, `loop`, `-L`, sizeArg, `-M`, `-K`); err != nil {
		_ = os.RemoveAll(stageDir)
		return ``, fmt.Errorf(`创建 loop 副本失败: %w`, err)
	}
	cleanupStage := func() { _ = os.RemoveAll(stageDir) }
	fail := func(format string, args ...any) (string, error) {
		cleanupStage()
		return ``, fmt.Errorf(format, args...)
	}

	stageCfg := readContainerConfigAt(stageDir)
	stageType, stageRoot := rootfsSpec(stageCfg)
	if strings.Compare(stageType, `loop`) != 0 || strings.Compare(stageRoot, ``) == 0 {
		return fail(`loop 副本未生成 loop rootfs（实际: %s）`, stageType)
	}
	if _, err := runHostFixed(diskGrowTimeout, `truncate`, []string{`-s`, strconv.FormatInt(target, 10), stageRoot}, 0); err != nil {
		return fail(`设置 loop 镜像容量失败: %w`, err)
	}
	if err := checkAndResizeFS(stageRoot); err != nil {
		return fail(`扩展 loop 副本文件系统失败: %w`, err)
	}
	stageCapacity, _, _ := loopDiskUsage(stageRoot)
	if stageCapacity < target {
		return fail(`loop 副本容量未生效：期望 %s，实际 %s`,
			formatDiskBytes(target), formatDiskBytes(stageCapacity))
	}

	finalDir := filepath.Join(lxcPath(), info.Name)
	// 备份必须放在 LXC 数据根目录之外，否则 LXC 会把备份目录当成一个容器。
	backupRoot := lxcPath() + `-backups`
	if err := os.MkdirAll(backupRoot, 0o700); err != nil { // #nosec G301 -- LXC 备份目录。
		return fail(`创建备份目录失败: %s`, err)
	}
	backupDir := filepath.Join(backupRoot, info.Name+`.bak.`+time.Now().Format(`20060102150405`))
	if _, err := os.Stat(backupDir); err == nil {
		return fail(`备份目录已存在: %s`, backupDir)
	}
	if err := os.Rename(finalDir, backupDir); err != nil {
		return fail(`备份原 rootfs 目录失败: %w`, err)
	}
	if err := os.MkdirAll(finalDir, 0o700); err != nil { // #nosec G301 -- LXC 容器目录。
		_ = os.Rename(backupDir, finalDir)
		return fail(`创建新容器目录失败: %w`, err)
	}
	// loop rootfs 仍需要一个挂载点目录（与 lxc-copy 生成的目录布局一致）。
	if err := os.MkdirAll(filepath.Join(finalDir, `rootfs`), 0o755); err != nil { // #nosec G301 -- LXC 挂载点。
		_ = os.RemoveAll(finalDir)
		_ = os.Rename(backupDir, finalDir)
		return fail(`创建 rootfs 挂载点失败: %w`, err)
	}
	finalRoot := filepath.Join(finalDir, `rootdev`)
	if err := os.Rename(stageRoot, finalRoot); err != nil {
		_ = os.RemoveAll(finalDir)
		_ = os.Rename(backupDir, finalDir)
		return fail(`移动 loop 镜像失败: %w`, err)
	}
	if err := os.Rename(filepath.Join(stageDir, `config`), filepath.Join(finalDir, `config`)); err != nil {
		_ = os.RemoveAll(finalDir)
		_ = os.Rename(backupDir, finalDir)
		return fail(`写入新容器配置失败: %w`, err)
	}
	if err := rewriteRootfsConfig(filepath.Join(finalDir, `config`), `loop:`+finalRoot, info.Name); err != nil {
		_ = os.RemoveAll(finalDir)
		_ = os.Rename(backupDir, finalDir)
		return fail(`更新 rootfs 配置失败: %w`, err)
	}
	cleanupStage()
	return backupDir, nil
}

// growLoopImage 原地扩展 loop 镜像并扩展其中的文件系统。
func growLoopImage(info DiskInfo, target int64) error {
	if _, err := runHostFixed(diskGrowTimeout, `truncate`, []string{`-s`, strconv.FormatInt(target, 10), info.RootfsPath}, 0); err != nil {
		return fmt.Errorf(`扩展 loop 镜像失败: %w`, err)
	}
	if err := checkAndResizeFS(info.RootfsPath); err != nil {
		return fmt.Errorf(`扩展 loop 文件系统失败: %w`, err)
	}
	return nil
}

// rollbackDirMigration 启动失败时把旧 rootfs 目录换回来。
func rollbackDirMigration(name, backupDir string) error {
	finalDir := filepath.Join(lxcPath(), name)
	failedDir := finalDir + `.failed.` + time.Now().Format(`20060102150405`)
	if err := os.Rename(finalDir, failedDir); err != nil {
		return err
	}
	return os.Rename(backupDir, finalDir)
}

func checkAndResizeFS(image string) error {
	// e2fsck 返回 1/2 都表示已修正问题，仍可继续 resize2fs。
	if _, err := runHostFixed(diskGrowTimeout, `e2fsck`, []string{`-f`, `-y`, image}, 0, 1, 2); err != nil {
		return err
	}
	_, err := runHostFixed(diskGrowTimeout, `resize2fs`, []string{image}, 0)
	return err
}
