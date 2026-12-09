// Package desktop 宿主机桌面转发：把宿主机已有的图形桌面（默认 :0）转发到 Web。
//
// 与宿主机终端（internal/service/ssh/hostterm.go）同构：
// 登录态接口签发一次性短时效票据 → WS 凭票据建连 → 服务端泵接。
// 差别只在「泵接对象」：终端是 PTY，桌面是 Apache Guacamole 协议桥：
//
//	浏览器（guacamole-common-js） ⇄ 本包 ⇄ guacd(4822) ⇄ VNC 采集端(5900) ⇄ 桌面会话
//
// 采集端分两类：X11 用 x11vnc（面板可代为拉起，随机口令、退出回收）；
// Wayland 的画面由合成器独占，采集端必须跑在会话内部（wayvnc / krfb），
// 面板只复用、不拉起 —— 见 wayland.go。
//
// 面板只做协议桥与进程编排，不实现 RFB/VNC 编解码：
//   - 握手（select / size / image → args → connect → ready）必须在服务端完成，
//     因为 guacamole-common-js 的 Client 不处理这些指令（它只把 data 交给 tunnel）；
//     args / ready 也不能转发给浏览器，否则会被静默丢弃甚至触发协议错误。
//   - 连接目标与凭据（VNC 地址 / 口令 / read-only 等）一律由服务端配置拼装，
//     浏览器只能传票据与受限的屏幕尺寸，杜绝把 WS 当作任意 TCP 代理。
//
// 访问准入复用 [terminal] allow_ips（桌面等价于坐在物理机前，与 root Shell 同级），
// 配置只有 [desktop] 段：地址类参数可在网页端查看，仍需 shell 侧修改生效。
package desktop

import (
	"errors"
	"net"
	"strings"
	"sync"

	desktopdata "cnb.cool/liumou178/GoPanel/internal/model/desktop"
)

// 缺省参数（config.Validate 会补齐，此处兜底直接调用服务层的场景，如测试）。
const (
	defaultDisplay   = `:0`
	defaultVNCAddr   = `127.0.0.1:5900`
	defaultGuacdAddr = `127.0.0.1:4822`
)

// Options 远程桌面运行参数（对应 config.toml [desktop] 段）。
type Options struct {
	Enabled      bool   // 是否启用远程桌面入口
	Display      string // 目标 X11 显示（如 :0）
	VNCAddr      string // 屏幕采集地址（本机 x11vnc 监听地址，面板视角）
	VNCPassword  string // VNC 口令（复用外部 VNC 服务时必填；自动拉起时留空则随机生成）
	AutoStartVNC bool   // 本机 VNC 未监听时是否由面板拉起 x11vnc
	GuacdAddr    string // 远程桌面网关（guacd）地址
	// VNCAddrForGuacd guacd 视角的采集地址（留空 = 取 VNCAddr）。
	//
	// 为什么需要两个地址：guacd 常以 docker 容器的形式部署，与面板不在同一个
	// netns。面板能连通的 127.0.0.1:5900 在容器里指向容器自身，guacd 因此
	// 一定连不上采集端 —— 而自检与面板侧的端口探测都只从宿主视角看，
	// 现象就是「所有指标全绿，画面永远出不来」。跨 netns 时由使用者显式填写
	// 容器可达的宿主地址（如 172.17.0.1:5900）。
	VNCAddrForGuacd string
	// ConfigFile 生效的面板配置文件路径（写 [desktop] 段用）。
	//
	// 仅「配置文件形态」有意义；容器 / 纯环境变量形态下留空，
	// 快捷配置会跳过写文件步骤并提示改用环境变量。
	ConfigFile string
}

// currentConfigFile 读取当前生效的配置文件路径（空表示无配置文件）。
func currentConfigFile() string {
	optionsMu.RLock()
	defer optionsMu.RUnlock()
	return options.ConfigFile
}

// 环境 / 依赖类错误哨兵（handler 据此返回可读提示）。
var (
	// ErrDisabled 远程桌面已在配置中关闭
	ErrDisabled = errors.New(`远程桌面功能未启用（[desktop] enabled = false）`)
	// ErrUnsupportedOS 非 Linux 宿主机
	ErrUnsupportedOS = errors.New(`远程桌面仅支持 Linux 宿主机`)
	// ErrNotRoot 面板非 root 运行
	ErrNotRoot = errors.New(`远程桌面需要面板以 root 权限运行（需访问桌面会话与采集端）`)
	// ErrDisplayUnavailable 未检测到目标桌面会话
	ErrDisplayUnavailable = errors.New(`未检测到目标桌面会话（默认 :0）：请先安装并启动图形桌面，或调整 [desktop] display`)
	// ErrWaylandCaptureMissing Wayland 会话下没有可复用的采集端（面板不能代为拉起）
	ErrWaylandCaptureMissing = errors.New(`检测到 Wayland 桌面会话：画面由合成器持有，` +
		`需在图形会话内自建采集端（wlroots 系 wayvnc、KDE krfb）并监听 [desktop] vnc_addr，` +
		`同时设置 auto_start_vnc = false`)
	// ErrVNCMissing 未安装 x11vnc
	ErrVNCMissing = errors.New(`未检测到 x11vnc：请安装（Debian/Ubuntu: apt install x11vnc；RHEL 系: dnf install x11vnc）`)
	// ErrVNCUnavailable VNC 服务不可用（未监听且未允许自动拉起 / 拉起失败）
	ErrVNCUnavailable = errors.New(`本机 VNC 服务不可用：请检查 VNC 采集端是否运行，或开启 [desktop] auto_start_vnc`)
	// ErrGuacdMissing 未安装或未运行 guacd
	ErrGuacdMissing = errors.New(`未检测到远程桌面网关 guacd（127.0.0.1:4822）：` +
		`请安装 guacd ≥ 1.5.0（apt install guacd），或 docker run -d --name guacd -p 127.0.0.1:4822:4822 guacamole/guacd:1.6.0`)
	// ErrGuacdTooOld guacd 版本过低（新握手协议自 1.5.0 起）
	ErrGuacdTooOld = errors.New(`远程桌面网关 guacd 版本过低（需要 ≥ 1.5.0）`)
)

// options 进程内配置（启动时注入一次，运行期只读）。
var (
	optionsMu sync.RWMutex
	options   = Options{
		Enabled:      true,
		Display:      defaultDisplay,
		VNCAddr:      defaultVNCAddr,
		AutoStartVNC: true,
		GuacdAddr:    defaultGuacdAddr,
	}
)

// Configure 注入配置（启动时由 internal/app/guards.go 调用一次）。
func Configure(opt Options) {
	opt.Display = normalize(opt.Display, defaultDisplay)
	opt.VNCAddr = normalize(opt.VNCAddr, defaultVNCAddr)
	opt.GuacdAddr = normalize(opt.GuacdAddr, defaultGuacdAddr)
	opt.VNCPassword = strings.TrimSpace(opt.VNCPassword)
	// 留空表示沿用 VNCAddr：不在这里写死默认地址，否则「配了不生效」
	// 会有第二个事实来源（见 config.validateDesktop 的同一条理由）。
	opt.VNCAddrForGuacd = strings.TrimSpace(opt.VNCAddrForGuacd)
	optionsMu.Lock()
	options = opt
	optionsMu.Unlock()
	// 配置变了，之前的链路探测结论不再成立（换地址 / 换口令都会改结果）
	invalidateLinkProbe()
}

// currentOptions 读取当前配置快照。
func currentOptions() Options {
	optionsMu.RLock()
	defer optionsMu.RUnlock()
	return options
}

// guacdVNCAddr 返回 guacd 视角的采集地址（未显式配置时沿用面板视角地址）。
//
// 只有拼装 guacd 的 connect 参数用它；端口探测、x11vnc 拉起仍用 VNCAddr ——
// 两者混用会让「面板能看到」被误当成「guacd 能看到」。
func (o Options) guacdVNCAddr() string {
	if v := strings.TrimSpace(o.VNCAddrForGuacd); strings.Compare(v, ``) != 0 {
		return v
	}
	return o.VNCAddr
}

// vncBindHost 返回采集端（面板拉起时）需要绑定的本机网卡地址；空串表示只监听回环。
//
// 判据收得很紧，只认「显式配置 + 该地址确实是本机网卡 + 非回环非 0.0.0.0」：
//   - 未配置 vnc_addr_for_guacd → 沿用 -localhost（默认安全口径不变）；
//   - host.docker.internal 这类主机名解析不出本机网卡 → 交回使用者自行起采集端；
//   - 0.0.0.0 / :: 明确拒绝：那等于把 RFB 端口暴露到所有网卡。
func (o Options) vncBindHost() string {
	host, _, err := net.SplitHostPort(o.guacdVNCAddr())
	if err != nil {
		return ``
	}
	ip := net.ParseIP(strings.Trim(host, `[]`))
	if ip == nil || ip.IsLoopback() || ip.IsUnspecified() {
		return ``
	}
	if !isHostAddress(ip) {
		return ``
	}
	return ip.String()
}

// vncProbeAddr 面板侧探测 / 等待采集端时使用的地址。
//
// 绑定了额外网卡时，采集端不再监听 127.0.0.1 —— 若仍拿 VNCAddr 探测，
// 「自己刚拉起的实例」会被判成没起来（waitVNCListening 超时），
// 于是每次连接都杀掉重建一遍。探测地址必须跟着绑定地址走。
func (o Options) vncProbeAddr() string {
	host := o.vncBindHost()
	if strings.Compare(host, ``) == 0 {
		return o.VNCAddr
	}
	_, port, err := net.SplitHostPort(o.VNCAddr)
	if err != nil {
		return o.VNCAddr
	}
	return net.JoinHostPort(host, port)
}

// isHostAddress 判断 IP 是否属于本机网卡（用于决定采集端能否绑定它）。
func isHostAddress(ip net.IP) bool {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, addr := range addrs {
		if netIP, ok := addr.(*net.IPNet); ok && netIP.IP.Equal(ip) {
			return true
		}
	}
	return false
}

// normalize 空值回落默认值并去空白。
func normalize(value, fallback string) string {
	if v := strings.TrimSpace(value); strings.Compare(v, ``) != 0 {
		return v
	}
	return fallback
}

// Status 汇总环境自检结果（管理页状态卡片用）。
func Status() desktopdata.StatusResult {
	opt := currentOptions()
	result := desktopdata.StatusResult{
		Enabled:         opt.Enabled,
		Display:         opt.Display,
		VNCAddr:         opt.VNCAddr,
		VNCAddrForGuacd: opt.guacdVNCAddr(),
		GuacdAddr:       opt.GuacdAddr,
		Checks:          make([]desktopdata.Check, 0, 5),
	}
	system := checkSystem(opt)
	display, session := checkDisplay(opt)
	result.SessionType = session
	vnc := checkVNC(opt, session)
	guacd := checkGuacd(opt)
	result.Checks = append(result.Checks, system, display, vnc, guacd)
	// 第五项：真实链路（前四项只从宿主视角看，见 link.go 文件头）。
	// 放在最后，因为它的判据要参考前四项的结果。
	result.Checks = append(result.Checks, checkLink(opt, result.Checks))

	result.Available = true
	for _, check := range result.Checks {
		if strings.Compare(check.Status, checkStatusFail) == 0 {
			result.Available = false
			if strings.Compare(result.Reason, ``) == 0 {
				result.Reason = check.Message
			}
		}
	}
	return result
}
