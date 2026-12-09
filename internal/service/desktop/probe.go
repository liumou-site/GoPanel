// probe.go 远程桌面环境自检：运行环境 / 桌面会话 / 屏幕采集 / guacd。
//
// 探测只读、无副作用（不会拉起进程、不改配置），供管理页状态卡片使用。
// 缺失依赖一律给出可执行的安装提示，面板自身不安装系统包
// （与 internal/service/route/permission.go 同口径）。
// 具体的系统探测原语（端口、显示 socket、版本解析）见 probe_helpers.go，
// Wayland 会话的采集端识别与提示见 wayland.go。
package desktop

import (
	"fmt"
	"os"
	"runtime"
	"strings"

	desktopdata "cnb.cool/liumou178/GoPanel/internal/model/desktop"
)

// 自检状态取值（与前端卡片配色对应）。
const (
	checkStatusOK   = `ok`
	checkStatusWarn = `warn`
	checkStatusFail = `fail`
)

// 安装提示文案（与错误哨兵保持同一份事实来源）。
const (
	hintDisplay = `请先安装并启动图形桌面（X11），或把 [desktop] display 改为实际显示号（如 :0）后重启面板`
	hintX11VNC  = `Debian/Ubuntu: apt install x11vnc；RHEL 系: dnf install x11vnc`
	hintGuacd   = `Debian/Ubuntu: apt install guacd（需 ≥ 1.5.0）；` +
		`或 docker run -d --name guacd -p 127.0.0.1:4822:4822 guacamole/guacd:1.6.0`
	hintGuacdRun = `guacd 已安装但未运行：systemctl enable --now guacd（容器部署请检查容器状态）`
)

// checkSystem 运行环境检查（系统 / 权限 / 开关）。
func checkSystem(opt Options) desktopdata.Check {
	if !opt.Enabled {
		return desktopdata.Check{Key: `system`, Label: `运行环境`, Status: checkStatusFail,
			Message: `远程桌面已在配置中关闭（[desktop] enabled = false）`,
			Hint:    `在 config.toml 的 [desktop] 段设置 enabled = true 后重启面板`}
	}
	if strings.Compare(runtime.GOOS, `linux`) != 0 {
		return desktopdata.Check{Key: `system`, Label: `运行环境`, Status: checkStatusFail,
			Message: fmt.Sprintf(`当前系统 %s 不支持远程桌面（仅 Linux）`, runtime.GOOS)}
	}
	if os.Geteuid() != 0 {
		return desktopdata.Check{Key: `system`, Label: `运行环境`, Status: checkStatusFail,
			Message: `面板当前非 root 运行，无法访问 X11 会话`,
			Hint:    `请以 root 运行面板（系统服务安装方式默认已满足）`}
	}
	return desktopdata.Check{Key: `system`, Label: `运行环境`, Status: checkStatusOK,
		Message: `Linux + root，满足远程桌面前置条件`}
}

// checkDisplay 桌面会话检查，同时给出会话类型（x11 / wayland / none）。
// Wayland 记为 warn 而非 fail：X11 socket 不存在是 Wayland 的正常形态，
// 是否可用由「采集端」一项决定（Wayland 允许复用管理员自建的采集端）。
func checkDisplay(opt Options) (desktopdata.Check, string) {
	session := sessionType(opt.Display)
	switch session {
	case sessionX11:
		return desktopdata.Check{Key: `display`, Label: `桌面会话`, Status: checkStatusOK,
			Message: fmt.Sprintf(`检测到 X11 桌面 %s（%s）`, opt.Display, displaySocketPath(opt.Display))}, session
	case sessionWayland:
		return desktopdata.Check{Key: `display`, Label: `桌面会话`, Status: checkStatusWarn,
			Message: `检测到 Wayland 桌面会话（无 X11 socket，x11vnc 抓不到 Wayland 画面）`,
			Hint:    waylandHint()}, session
	default:
		return desktopdata.Check{Key: `display`, Label: `桌面会话`, Status: checkStatusFail,
			Message: fmt.Sprintf(`未检测到桌面会话（%s 不存在且无 Wayland 线索）`, displaySocketPath(opt.Display)),
			Hint:    hintDisplay}, session
	}
}

// checkVNC 屏幕采集检查（VNC 是否已监听 / x11vnc 是否可用 / Wayland 采集端）。
//
// 探测地址用 vncProbeAddr()：面板拉起的实例可能绑在指定网卡上（见 vnc.go），
// 固定按 vnc_addr 探测会把「已在监听」误判成「没起来」。
func checkVNC(opt Options, session string) desktopdata.Check {
	probeAddr := opt.vncProbeAddr()
	if vncReachable(probeAddr) {
		message := fmt.Sprintf(`VNC 服务已在监听（%s），将直接复用`, probeAddr)
		if strings.Compare(session, sessionWayland) == 0 {
			message = fmt.Sprintf(`已检测到 Wayland 采集端（%s），将直接复用`, probeAddr)
		}
		return desktopdata.Check{Key: `vnc`, Label: `屏幕采集`, Status: checkStatusOK, Message: message}
	}
	if !isLocalAddr(opt.VNCAddr) {
		return desktopdata.Check{Key: `vnc`, Label: `屏幕采集`, Status: checkStatusFail,
			Message: fmt.Sprintf(`外部 VNC 服务 %s 不可达`, opt.VNCAddr),
			Hint:    `请确认该地址的 VNC 服务已启动，或把 [desktop] vnc_addr 改为本机地址`}
	}
	// Wayland：采集端必须在图形会话内运行，面板无法以 root 代为拉起
	if strings.Compare(session, sessionWayland) == 0 {
		return desktopdata.Check{Key: `vnc`, Label: `屏幕采集`, Status: checkStatusFail,
			Message: fmt.Sprintf(`Wayland 会话需要外部采集端，%s 未监听`, opt.VNCAddr),
			Hint:    waylandHint()}
	}
	if !x11vncAvailable() {
		return desktopdata.Check{Key: `vnc`, Label: `屏幕采集`, Status: checkStatusFail,
			Message: `未检测到 x11vnc（屏幕采集依赖）`, Hint: hintX11VNC}
	}
	if !opt.AutoStartVNC {
		return desktopdata.Check{Key: `vnc`, Label: `屏幕采集`, Status: checkStatusFail,
			Message: `x11vnc 已安装但未运行，且未开启自动拉起`,
			Hint:    `启动 x11vnc 监听 ` + opt.VNCAddr + `，或在 [desktop] 段设置 auto_start_vnc = true`}
	}
	return desktopdata.Check{Key: `vnc`, Label: `屏幕采集`, Status: checkStatusWarn,
		Message: fmt.Sprintf(`x11vnc 已安装，连接时由面板拉起并监听 %s`, probeAddr)}
}

// checkGuacd 远程桌面网关检查（可达性与版本）。
func checkGuacd(opt Options) desktopdata.Check {
	version, versionKnown := guacdVersion()
	if !guacdReachable(opt.GuacdAddr) {
		if !guacdInstalled() {
			return desktopdata.Check{Key: `guacd`, Label: `远程桌面网关`, Status: checkStatusFail,
				Message: fmt.Sprintf(`未检测到远程桌面网关 guacd（%s）`, opt.GuacdAddr),
				Hint:    hintGuacd}
		}
		return desktopdata.Check{Key: `guacd`, Label: `远程桌面网关`, Status: checkStatusFail,
			Message: fmt.Sprintf(`guacd 已安装但 %s 不可达`, opt.GuacdAddr), Hint: hintGuacdRun}
	}
	if versionKnown && !guacdVersionSupported(version) {
		return desktopdata.Check{Key: `guacd`, Label: `远程桌面网关`, Status: checkStatusFail,
			Message: fmt.Sprintf(`guacd %s 版本过低（握手协议需 ≥ 1.5.0）`, version),
			Hint:    `升级到 1.5.0+（推荐 1.6.0：docker run -d -p 127.0.0.1:4822:4822 guacamole/guacd:1.6.0）`}
	}
	message := fmt.Sprintf(`guacd 已就绪（%s）`, opt.GuacdAddr)
	if versionKnown {
		message = fmt.Sprintf(`guacd %s 已就绪（%s）`, version, opt.GuacdAddr)
	}
	return desktopdata.Check{Key: `guacd`, Label: `远程桌面网关`, Status: checkStatusOK, Message: message}
}
