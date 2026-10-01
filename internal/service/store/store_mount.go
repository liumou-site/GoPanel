// store_mount.go 挂载目录权限准备。
//
// 部分镜像以非 root 用户运行（例如 GoSpeedTest 的 uid 10001），而面板创建的宿主
// 目录属主是面板进程用户，容器内进程会因无写权限而启动失败。应用可在 [[volumes]]
// 中按目录声明 uid，安装前由面板：
//   - 补齐缺失的宿主机目录；
//   - 递归把目录及其内容属主调整为 uid:uid（含上一次安装留下的数据）。
//
// 仅处理相对路径挂载：绝对路径属于宿主机全局路径，不代为调整，只在计划中提示。
package service

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// 挂载目录相关常量
const (
	// storeMountDirPerm 新建挂载目录权限
	storeMountDirPerm = 0o755
	// storeMountLogPrefix 挂载目录处理结果在安装日志中的前缀
	storeMountLogPrefix = `[挂载目录权限]`
	// storeMountWarningPrefix 挂载目录告警在安装日志中的前缀
	storeMountWarningPrefix = `[挂载目录权限] 警告: `
)

// StoreMountPlan 单个挂载目录的权限处理计划（随安装计划返回，供前端预览）
type StoreMountPlan struct {
	Host string `json:"host"` // 声明的挂载路径（原样展示）
	Dir  string `json:"dir"`  // 实际处理的宿主机绝对路径
	UID  int    `json:"uid"`  // 目标属主 uid
}

// planStoreMounts 计算需要准备权限的挂载目录：仅取声明了 uid 的相对路径挂载，
// 其余跳过并给出原因（绝对路径、越界路径）。
func planStoreMounts(spec *StoreAppSpec, workDir string) ([]StoreMountPlan, []string) {
	plans := make([]StoreMountPlan, 0, len(spec.Volumes))
	skipped := make([]string, 0)
	for _, mount := range spec.Volumes {
		if mount.UID <= 0 {
			continue
		}
		host := strings.TrimSpace(mount.Host)
		if host == `` {
			continue
		}
		if filepath.IsAbs(host) {
			skipped = append(skipped, fmt.Sprintf(
				`挂载 %s 是宿主机绝对路径，未自动调整属主（需要时请手动执行 chown -R %d:%d %s）`,
				host, mount.UID, mount.UID, host))
			continue
		}
		dir := filepath.Clean(filepath.Join(workDir, host))
		if rel, err := filepath.Rel(workDir, dir); err != nil || rel == `..` || strings.HasPrefix(rel, `..`+string(os.PathSeparator)) {
			skipped = append(skipped, fmt.Sprintf(`挂载 %s 超出应用目录范围，已忽略`, host))
			continue
		}
		plans = append(plans, StoreMountPlan{Host: host, Dir: dir, UID: mount.UID})
	}
	return plans, skipped
}

// prepareStoreMountDirs 创建挂载目录并按 uid 调整属主。
// 返回处理日志与告警：权限调整失败不阻断安装（面板非 root 运行时给出可执行的手工命令）。
func prepareStoreMountDirs(plans []StoreMountPlan) ([]string, []string) {
	logs := make([]string, 0, len(plans))
	warnings := make([]string, 0)
	for _, plan := range plans {
		if err := ensureStoreMountPath(plan.Dir); err != nil {
			warnings = append(warnings, fmt.Sprintf(`准备挂载目录 %s 失败: %v`, plan.Host, err))
			continue
		}
		if err := chownStoreMountTree(plan.Dir, plan.UID); err != nil {
			warnings = append(warnings, fmt.Sprintf(
				`调整挂载目录 %s 属主为 %d:%d 失败: %v（面板需以 root 运行，或手动执行 chown -R %d:%d %s）`,
				plan.Host, plan.UID, plan.UID, err, plan.UID, plan.UID, plan.Host))
			continue
		}
		logs = append(logs, fmt.Sprintf(`挂载目录 %s 属主已设为 %d:%d`, plan.Host, plan.UID, plan.UID))
	}
	return logs, warnings
}

// ensureStoreMountPath 确保挂载路径存在：目录挂载补齐目录，已存在的文件挂载保持原样
func ensureStoreMountPath(path string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	return os.MkdirAll(path, storeMountDirPerm)
}

// chownStoreMountTree 递归调整挂载路径属主（目录含其内容，文件仅自身；符号链接不跟随）
func chownStoreMountTree(dir string, uid int) error {
	return filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return os.Lchown(path, uid, uid)
		}
		return os.Chown(path, uid, uid)
	})
}

// formatStoreMountLogs 汇总挂载目录处理结果（日志与告警一并回显到安装日志）
func formatStoreMountLogs(logs []string, warnings []string) string {
	if len(logs) == 0 && len(warnings) == 0 {
		return ``
	}
	lines := make([]string, 0, len(logs)+len(warnings))
	for _, line := range logs {
		lines = append(lines, storeMountLogPrefix+` `+line)
	}
	for _, line := range warnings {
		lines = append(lines, storeMountWarningPrefix+line)
	}
	return strings.Join(lines, "\n") + "\n"
}
