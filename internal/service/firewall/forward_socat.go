// forward_socat.go socat 转发引擎：参数拼装与进程生命周期。
//
// 设计要点：
//   - 参数拼装是**纯函数**（socatArgs），单测不依赖 socat 二进制；
//   - 进程以 Setsid 脱离面板会话：面板重启不会顺手带走转发（与 systemd
//     模式互为兜底），退出由 Wait goroutine 回收，不产生僵尸；
//   - 启动后短暂探测存活：socat 遇到端口占用 / 参数错误会立即退出，
//     这时要把日志尾部带回来当错误原因，而不是让用户看到「配了没反应」。
package firewall

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	firewalldata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/firewall"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/util"
)

// socatBin socat 可执行文件名。
const socatBin = `socat`

// socatStartupWindow socat 启动后的存活探测窗口（占用/参数错误会立即退出）。
const socatStartupWindow = 500 * time.Millisecond

// socatLogSuffix 每条规则一个独立日志（data/logs 下，便于按规则排障）。
const socatLogSuffix = `.log`

// SocatSpec socat 命令要素（由 DB 记录转换而来）。
type SocatSpec struct {
	Protocol string // tcp / udp
	SrcPort  string // 监听端口
	DstIP    string // 目标地址（空=本机）
	DstPort  string // 目标端口
	InIface  string // 入口网卡（空=全部）
}

// specOfRecord 从 DB 记录提取 socat 要素。
func specOfRecord(m *firewalldata.PortForwardRecord) SocatSpec {
	return SocatSpec{
		Protocol: m.Protocol, SrcPort: m.SrcPort,
		DstIP: m.DstIP, DstPort: m.DstPort, InIface: m.InIface,
	}
}

// dstHostPort 目标地址归一：空 / 回环一律落 127.0.0.1。
func dstHostPort(spec SocatSpec) string {
	host := strings.TrimSpace(spec.DstIP)
	if host == `` {
		host = `127.0.0.1`
	}
	return host + `:` + strings.TrimSpace(spec.DstPort)
}

// socatArgs 拼装 socat 命令行参数（纯函数）。
//
// TCP: -d TCP-LISTEN:<src>,fork,reuseaddr[,bind=<iface>] TCP:<dst>:<port>
// UDP: -d UDP-LISTEN:<src>,fork,reuseaddr[,bind=<iface>] UDP:<dst>:<port>
//
// fork：每连接一个子进程，多客户端并发必需；reuseaddr：停掉后能立刻重听，
// 避免 TIME_WAIT 让重启转发规则失败（旧 nat 方案没有这个痛点）。
func socatArgs(spec SocatSpec) []string {
	listen := strings.ToUpper(strings.TrimSpace(spec.Protocol)) + `-LISTEN:` +
		strings.TrimSpace(spec.SrcPort) + `,fork,reuseaddr`
	if iface := strings.TrimSpace(spec.InIface); iface != `` {
		listen += `,bind=` + iface
	}
	target := strings.ToUpper(strings.TrimSpace(spec.Protocol)) + `:` + dstHostPort(spec)
	return []string{`-d`, listen, target}
}

// socatCommandLine 实际下发的完整命令（列表页展示与排障用）。
func socatCommandLine(binPath string, spec SocatSpec) string {
	return strings.TrimSpace(binPath + ` ` + strings.Join(socatArgs(spec), ` `))
}

// logFilePath 规则日志路径（安装目录下 data/logs/forward-<uuid>.log）。
//
// 用 PanelWorkDir 而非相对路径：systemd unit 的 WorkingDirectory 是安装目录，
// 而面板进程的 CWD 在异常场景下可能被改掉（相对路径会写到莫名的地方）。
func logFilePath(uuid string) string {
	return filepath.Join(util.PanelWorkDir(), `data`, `logs`, `forward-`+uuid+socatLogSuffix)
}

// socatPath 解析 socat 绝对路径（unit 的 ExecStart 不能用裸命令名）。
func (s *ForwardService) socatPath() (string, error) {
	bin, err := exec.LookPath(socatBin)
	if err != nil {
		return ``, ErrSocatMissing
	}
	return bin, nil
}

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
