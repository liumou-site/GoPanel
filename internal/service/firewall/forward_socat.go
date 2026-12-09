// forward_socat.go socat 转发引擎：参数拼装与公共解析（跨平台部分）。
//
// 平台隔离：进程生命周期（startSocat / waitSocatAlive / stopSocat / socatAlive）
// 依赖 syscall.Setsid / Kill，是 Linux 专属 —— 见 forward_socat_linux.go
// 与 forward_socat_other.go（非 Linux 平台的占位实现）。
//
// 设计要点：
//   - 参数拼装是**纯函数**（socatArgs），单测不依赖 socat 二进制；
//   - 进程以 Setsid 脱离面板会话：面板重启不会顺手带走转发（与 systemd
//     模式互为兜底），退出由 Wait goroutine 回收，不产生僵尸；
//   - 启动后短暂探测存活：socat 遇到端口占用 / 参数错误会立即退出，
//     这时要把日志尾部带回来当错误原因，而不是让用户看到「配了没反应」。
package firewall

import (
	"os/exec"
	"strings"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
)

// socatBin socat 可执行文件名。
const socatBin = `socat`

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
	if strings.Compare(host, ``) == 0 {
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
	if iface := strings.TrimSpace(spec.InIface); strings.Compare(iface, ``) != 0 {
		listen += `,bind=` + iface
	}
	target := strings.ToUpper(strings.TrimSpace(spec.Protocol)) + `:` + dstHostPort(spec)
	return []string{`-d`, listen, target}
}

// socatCommandLine 实际下发的完整命令（列表页展示与排障用）。
func socatCommandLine(binPath string, spec SocatSpec) string {
	return strings.TrimSpace(binPath + ` ` + strings.Join(socatArgs(spec), ` `))
}

// socatPath 解析 socat 绝对路径（unit 的 ExecStart 不能用裸命令名）。
func (s *ForwardService) socatPath() (string, error) {
	bin, err := exec.LookPath(socatBin)
	if err != nil {
		return ``, ErrSocatMissing
	}
	return bin, nil
}
