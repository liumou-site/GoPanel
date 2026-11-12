//go:build linux

// forward_socat_linux.go socat 转发引擎的进程生命周期（Linux 专属）：
// Setsid 脱离进程组、Kill 探活与停止均为 syscall 提供，仅 Linux 存在。
package firewall

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// startSocat 以兜底（面板托管）模式拉起一条转发规则，返回进程 pid。
func (s *ForwardService) startSocat(m *firewalldata.PortForwardRecord) (int, error) {
	bin, err := s.socatPath()
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(filepath.Dir(logFilePath(m.Uuid)), 0o750); err != nil {
		return 0, fmt.Errorf(`创建转发日志目录失败: %v`, err)
	}
	logFile, err := os.OpenFile(logFilePath(m.Uuid),
		os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return 0, fmt.Errorf(`打开转发日志失败: %v`, err)
	}
	args := socatArgs(specOfRecord(m))
	// #nosec G204 -- bin 来自 exec.LookPath（socat 固定名），args 由 socatArgs
	// 从已校验字段拼装（协议/端口/网卡均有白名单校验），不经 shell、无注入面
	cmd := exec.Command(bin, args...)
	cmd.Stdout, cmd.Stderr = logFile, logFile
	// Setsid：脱离面板进程组，面板重启 / 终端关闭都不会带走转发进程
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return 0, fmt.Errorf(`启动 socat 失败: %v`, err)
	}
	// Wait 回收退出码，避免子进程变僵尸；退出即本次生命结束
	go func() {
		_ = cmd.Wait()
		_ = logFile.Close()
	}()
	if !s.waitSocatAlive(cmd, socatStartupWindow) {
		return 0, fmt.Errorf(`socat 启动后立即退出（%s），请查看日志 %s`, socatTail(m.Uuid), logFilePath(m.Uuid))
	}
	return cmd.Process.Pid, nil
}

// waitSocatAlive 在窗口期内持续探测进程是否还活着。
func (s *ForwardService) waitSocatAlive(cmd *exec.Cmd, window time.Duration) bool {
	deadline := time.Now().Add(window)
	for time.Now().Before(deadline) {
		if cmd.Process == nil {
			return false
		}
		if err := syscall.Kill(cmd.Process.Pid, 0); err != nil {
			return false // 进程已退出（ESRCH）
		}
		time.Sleep(20 * time.Millisecond)
	}
	return true
}

// stopSocat 停止兜底模式的转发进程（先 TERM 进程组，再补 KILL）。
func (s *ForwardService) stopSocat(pid int) error {
	if pid <= 0 {
		return nil
	}
	if err := syscall.Kill(-pid, syscall.SIGTERM); err != nil {
		// 进程组不存在（单进程已成孤儿组长）时退回单进程信号
		if err2 := syscall.Kill(pid, syscall.SIGTERM); err2 != nil {
			return nil // 已经不在了，视为停止成功
		}
	}
	// 给最多 2 秒优雅退出，之后强杀
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); err != nil {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	_ = syscall.Kill(pid, syscall.SIGKILL)
	return nil
}

// socatAlive pid 是否仍在运行（不区分子进程形态，只回答「还在不在」）。
func socatAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	return syscall.Kill(pid, 0) == nil
}

// socatStartupWindow socat 启动后的存活探测窗口（占用/参数错误会立即退出）。
const socatStartupWindow = 500 * time.Millisecond

// socatLogSuffix 每条规则一个独立日志（data/logs 下，便于按规则排障）。
const socatLogSuffix = `.log`

// logFilePath 规则日志路径（安装目录下 data/logs/forward-<uuid>.log）。
//
// 用 PanelWorkDir 而非相对路径：systemd unit 的 WorkingDirectory 是安装目录，
// 而面板进程的 CWD 在异常场景下可能被改掉（相对路径会写到莫名的地方）。
func logFilePath(uuid string) string {
	return filepath.Join(util.PanelWorkDir(), `data`, `logs`, `forward-`+uuid+socatLogSuffix)
}

// socatTail 读日志尾部（错误原因带回给用户）。
func socatTail(uuid string) string {
	data, err := os.ReadFile(logFilePath(uuid))
	if err != nil || len(data) == 0 {
		return `无日志输出`
	}
	text := strings.TrimSpace(string(data))
	if len(text) > 300 {
		text = text[len(text)-300:]
	}
	return strings.ReplaceAll(text, "\n", `; `)
}
