// pidfile.go 面板进程 PID 文件管理（Linux 标准：/run/<服务名>.pid）。
//
// 服务启动时把自身进程号写入 /run/gopanel.pid，优雅退出时清除；
// systemd unit（service.go newService）的 PIDFile= 声明同一路径，
// 外部工具（监控 / 兜底脚本）即可按标准位置定位主进程。
// /run 不可写（非 root 前台运行等场景）时依次回退 $XDG_RUNTIME_DIR、
// 系统临时目录；全部失败仅告警不阻断启动——PID 文件是运维定位手段，
// 不是功能依赖。面板内重启（syscall.Exec）PID 不变，文件始终有效。
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// pidFileName PID 文件名（与 systemd 服务名一致）。
const pidFileName = `gopanel.pid`

// pidFilePrimary Linux 标准运行时目录下的 PID 文件（与 unit PIDFile= 同路径）。
const pidFilePrimary = `/run/` + pidFileName

// acquiredPIDFile 本进程实际写入的 PID 文件路径（AcquirePIDFile 成功后设置）。
var acquiredPIDFile string

// AcquirePIDFile 把自身进程号写入标准 PID 文件，返回实际使用的路径。
// 写入前若发现残留 PID 且对应进程仍在运行，记警告日志（可能已有实例）。
// 全部候选路径不可写时返回错误，由调用方决定是否告警。
func AcquirePIDFile() (string, error) {
	candidates := []string{pidFilePrimary}
	if dir := os.Getenv(`XDG_RUNTIME_DIR`); strings.Compare(dir, ``) != 0 {
		candidates = append(candidates, filepath.Join(dir, pidFileName))
	}
	candidates = append(candidates, filepath.Join(os.TempDir(), pidFileName))
	var lastErr error
	for _, path := range candidates {
		if stale := readPID(path); stale > 0 && stale != os.Getpid() && processAlive(stale) {
			logger.Warn(`PID 文件存在其他存活进程号（可能已有实例在运行）`,
				zap.String(`path`, path), zap.Int(`pid`, stale))
		}
		if err := os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o600); err != nil { // #nosec G703 -- 路径为面板 pid 文件（安装目录 / 运行目录内固定文件名）
			lastErr = err
			continue
		}
		acquiredPIDFile = path
		return path, nil
	}
	return ``, fmt.Errorf(`PID 文件全部候选路径不可写（最后错误: %v）`, lastErr)
}

// ReleasePIDFile 清除本进程写入的 PID 文件（优雅退出时调用，best-effort）。
// 仅当文件内容仍是自身 PID 时才删除，避免竞态下误删新实例的文件。
func ReleasePIDFile() {
	if strings.Compare(acquiredPIDFile, ``) == 0 {
		return
	}
	if readPID(acquiredPIDFile) == os.Getpid() {
		if err := os.Remove(acquiredPIDFile); err != nil {
			logger.Warn(`PID 文件清除失败`, zap.String(`path`, acquiredPIDFile), zap.Error(err))
		}
	}
	acquiredPIDFile = ``
}

// readPID 读取 PID 文件内容（缺失或非法返回 0）。标准格式为单行数字。
func readPID(path string) int {
	data, err := os.ReadFile(path) // #nosec G304,G703 -- 路径为面板 pid 文件（安装目录 / 运行目录内固定文件名）
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return 0
	}
	return pid
}
