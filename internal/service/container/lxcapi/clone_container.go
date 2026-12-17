// clone_container.go LXC 容器克隆：复制 rootfs 与面板附加磁盘，生成独立配置。
//
// 不直接使用 lxc-copy -s：面板的 rootfs 可能是 dir 或 loop，且附加磁盘与
// 数字 ID 目录强绑定。手工复制并改写配置可以保证克隆容器的磁盘布局仍落在
// /opt/gopanel/data/lxc/disk/<新 ID>/，避免 lxc-copy 把 rootfs 放回默认路径。
//
// 克隆拆成可单独推进的阶段（PrepareClone → CopyRootfs → CopyDataDisks →
// WriteConfig → RestoreSource → StartNew），后台任务据此逐步展示过程状态；
// 任何阶段失败调用 Abort 回滚新容器现场并恢复源容器运行状态。
package lxcapi

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// CloneSession 克隆过程中的分阶段状态。
type CloneSession struct {
	opt            CloneContainerOptions
	name           string
	newName        string
	sourceID       int64
	newID          int64
	kind           string
	sourceRoot     string
	sourceDiskRoot string
	newDiskRoot    string
	wasRunning     bool
	targetDir      string
	rootfsLine     string
	warnings       []string
	aborted        bool
}

// PrepareClone 校验参数、分配新容器 ID、必要时停止源容器并创建目标目录。
// 返回错误时已完成的反向操作（释放新 ID / 恢复源容器）在内部清理。
func PrepareClone(opt CloneContainerOptions) (*CloneSession, error) {
	name := strings.TrimSpace(opt.Name)
	newName := strings.TrimSpace(opt.NewName)
	if !validContainerName(name) || !validContainerName(newName) {
		return nil, fmt.Errorf(`容器名不合法`)
	}
	if name == newName {
		return nil, fmt.Errorf(`新容器名不能与源容器相同`)
	}
	exists, err := containerExists(name)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, fmt.Errorf(`容器 %s 不存在`, name)
	}
	if exists, err = containerExists(newName); err != nil {
		return nil, err
	}
	if exists {
		return nil, fmt.Errorf(`容器名 %s 已被占用`, newName)
	}
	sourceID, err := containerID(name)
	if err != nil {
		return nil, err
	}
	newID, err := containerID(newName)
	if err != nil {
		return nil, err
	}
	kind, sourceRoot := rootfsSpec(readContainerConfig(name))
	if kind != `dir` && kind != `loop` {
		_ = releaseContainerID(newName)
		return nil, fmt.Errorf(`rootfs 后端 %s 暂不支持克隆`, kind)
	}
	sourceDiskRoot := containerDiskRootByName(name)
	if strings.Compare(sourceDiskRoot, ``) == 0 {
		sourceDiskRoot = containerDiskRoot(sourceID)
	}
	newDiskRoot := containerDiskRootAt(filepath.Dir(sourceDiskRoot), newID)
	s := &CloneSession{
		opt: opt, name: name, newName: newName, sourceID: sourceID, newID: newID,
		kind: kind, sourceRoot: sourceRoot, sourceDiskRoot: sourceDiskRoot, newDiskRoot: newDiskRoot,
		wasRunning: wasRunningState(name), targetDir: filepath.Join(lxcPath(), newName),
	}
	if s.wasRunning {
		if _, err = runLXCTimeout(`stop`, 90*time.Second, `-n`, name); err != nil {
			_ = releaseContainerID(newName)
			return nil, fmt.Errorf(`停止源容器失败: %w`, err)
		}
	}
	if err := os.MkdirAll(s.targetDir, 0o700); err != nil { // #nosec G301 -- LXC 容器目录。
		_ = releaseContainerID(newName)
		restartContainerIf(name, s.wasRunning)
		return nil, fmt.Errorf(`创建目标容器目录失败: %w`, err)
	}
	return s, nil
}

// SourceName 源容器名。
func (s *CloneSession) SourceName() string { return s.name }

// NewName 克隆出的新容器名。
func (s *CloneSession) NewName() string { return s.newName }

// ContainerID 新容器分配到的数字 ID。
func (s *CloneSession) ContainerID() int64 { return s.newID }

// RootfsType 源容器 rootfs 后端类型（dir / loop）。
func (s *CloneSession) RootfsType() string { return s.kind }

// SourceWasRunning 克隆开始时源容器是否在运行（克隆后会恢复）。
func (s *CloneSession) SourceWasRunning() bool { return s.wasRunning }

// RootfsCopyTotal 预估 rootfs 复制的总字节数（进度百分比换算；0 表示未知）。
func (s *CloneSession) RootfsCopyTotal() int64 {
	return rootfsCopyTotal(s.kind, s.sourceRoot)
}

// CopyRootfs 复制源 rootfs 到新容器磁盘目录；progress 非空时按约 2s 汇报进度。
func (s *CloneSession) CopyRootfs(progress func(done, total int64)) error {
	line, err := cloneContainerRootfs(cloneRootfsParams{
		newName: s.newName, newID: s.newID, newDiskRoot: s.newDiskRoot,
		kind: s.kind, source: s.sourceRoot, progress: progress,
	})
	if err != nil {
		return err
	}
	s.rootfsLine = line
	return nil
}

// CopyDataDisks 复制源容器的面板附加磁盘，返回被复制的磁盘名列表。
func (s *CloneSession) CopyDataDisks() ([]string, error) {
	root := s.sourceDiskRoot
	entries, err := os.ReadDir(root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf(`读取源容器磁盘目录失败: %w`, err)
	}
	var copied []string
	for _, entry := range entries {
		name := entry.Name()
		if strings.Compare(name, rootfsDiskName) == 0 || strings.Compare(name, `rootdev`) == 0 || strings.HasPrefix(name, `.`) {
			continue
		}
		if !entry.IsDir() || !validDiskName(name) {
			continue
		}
		if err := copyTree(filepath.Join(root, name), filepath.Join(s.newDiskRoot, name)); err != nil {
			return copied, fmt.Errorf(`复制数据磁盘 %s 失败: %w`, name, err)
		}
		copied = append(copied, name)
	}
	return copied, nil
}

// WriteConfig 生成并写入克隆容器配置，同时复制面板镜像元数据。
// 返回值 warnings 记录配置继承带来的冲突提示（如静态 IP 冲突）。
func (s *CloneSession) WriteConfig() ([]string, error) {
	cfgData, warnings, err := rewriteCloneConfig(rewriteCloneConfigParams{
		sourceName: s.name, newName: s.newName, newRootfs: s.rootfsLine,
		oldRoot: s.sourceDiskRoot, newRoot: s.newDiskRoot,
	})
	if err != nil {
		return nil, err
	}
	cfgPath := filepath.Join(s.targetDir, `config`)
	if err := os.WriteFile(cfgPath, cfgData, 0o640); err != nil { // #nosec G306 -- LXC 配置权限。
		return warnings, fmt.Errorf(`写入克隆配置失败: %w`, err)
	}
	// 复制面板镜像元数据，让克隆容器的详情仍显示来源镜像。
	if data, err := os.ReadFile(imageMetaPath(s.name)); err == nil {
		_ = os.WriteFile(imageMetaPath(s.newName), data, 0o640) // #nosec G306 G703 -- 元数据权限与 config 一致，newName 已校验。
	}
	s.warnings = append(s.warnings, warnings...)
	return warnings, nil
}

// RestoreSource 若源容器原本在运行则重新启动；失败作为警告记录，不算克隆失败。
func (s *CloneSession) RestoreSource() []string {
	if !s.wasRunning {
		return nil
	}
	if _, err := runLXCTimeout(`start`, 90*time.Second, `-n`, s.name, `-d`); err != nil {
		warning := `源容器克隆后重新启动失败: ` + err.Error()
		s.warnings = append(s.warnings, warning)
		return []string{warning}
	}
	return nil
}

// StartNew 按 opt.Start 启动新容器；启动失败记入 StartError 而不是让克隆失败。
func (s *CloneSession) StartNew() (started bool, startErr string) {
	if !s.opt.Start {
		return false, ``
	}
	if _, err := runLXCTimeout(`start`, 90*time.Second, `-n`, s.newName, `-d`); err != nil {
		return false, err.Error()
	}
	return true, ``
}

// Abort 回滚克隆现场：删除已写入的新容器目录 / 磁盘目录并释放新 ID，恢复源容器。
// 返回带阶段名的错误，供任务失败原因展示。
func (s *CloneSession) Abort(step string, cause error) error {
	if !s.aborted {
		s.aborted = true
		_ = os.RemoveAll(filepath.Join(lxcPath(), s.newName))
		_ = removeContainerDiskRootAt(s.newDiskRoot)
		_ = releaseContainerID(s.newName)
		restartContainerIf(s.name, s.wasRunning)
	}
	return fmt.Errorf(`%s: %w`, step, cause)
}

// Result 汇总克隆结果。
func (s *CloneSession) Result(started bool, startErr string) CloneContainerResult {
	return CloneContainerResult{
		Name: s.name, NewName: s.newName, ContainerID: s.newID,
		RootfsType: s.kind, Started: started, StartError: startErr,
		Warnings: append([]string(nil), s.warnings...),
	}
}

// CloneContainer 克隆一个 LXC 容器（同步入口：按阶段依次执行，失败即回滚）。
func CloneContainer(opt CloneContainerOptions) (CloneContainerResult, error) {
	s, err := PrepareClone(opt)
	if err != nil {
		return CloneContainerResult{}, err
	}
	if err := s.CopyRootfs(nil); err != nil {
		return CloneContainerResult{}, s.Abort(`复制 rootfs 失败`, err)
	}
	if _, err := s.CopyDataDisks(); err != nil {
		return CloneContainerResult{}, s.Abort(`复制附加磁盘失败`, err)
	}
	if _, err := s.WriteConfig(); err != nil {
		return CloneContainerResult{}, s.Abort(`生成克隆配置失败`, err)
	}
	s.RestoreSource()
	started, startErr := s.StartNew()
	return s.Result(started, startErr), nil
}
