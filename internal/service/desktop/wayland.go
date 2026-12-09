// wayland.go Wayland 桌面会话适配。
//
// Wayland 与 X11 的采集模型不同：画面由合成器独占持有，没有任何进程能以 root
// 身份抓取「别人的会话」。采集端（wayvnc / krfb）必须运行在图形会话内部，
// 依赖该会话的 XDG_RUNTIME_DIR 与 WAYLAND_DISPLAY，root 直接 fork 拿不到这两个
// 环境，因此 Wayland 下**不支持面板自动拉起**，只支持「复用管理员自建采集端」。
//
// 本文件只做只读探测与提示拼装（读 /proc、glob /run/user），不拉起进程、不改配置，
// 与 probe_helpers.go 同口径。
package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// 会话类型取值（与前端 session_type 文案对应）。
const (
	sessionX11     = `x11`
	sessionWayland = `wayland`
	sessionNone    = `none`
)

// Wayland 采集端可执行文件名与合成器进程名（按合成器区分采集端）。
const (
	captureWayvnc   = `wayvnc` // wlroots 系：sway / wayfire / labwc / river
	captureKrfb     = `krfb`   // KDE Plasma Wayland
	compositorGnome = `gnome-shell`
	compositorKDE   = `kwin_wayland`
)

// waylandCompositors 已知的 Wayland 合成器进程名（/proc/*/comm）。
var waylandCompositors = map[string]struct{}{
	compositorGnome:       {},
	compositorKDE:         {},
	`sway`:                {},
	`wayfire`:             {},
	`labwc`:               {},
	`river`:               {},
	`ukui-kwin_wayland`:   {},
	`ukui-kwin-wayland`:   {},
	`deepin-kwin_wayland`: {},
}

// sessionType 判断宿主机桌面会话类型。
//
// Wayland 优先：Wayland 桌面通常同时存在 XWayland 的 /tmp/.X11-unix/X0，
// 若先看 X11 socket 会把 Wayland 误判成 X11，随后拉起 x11vnc 只能抓到
// XWayland 根窗口（甚至直接失败），用户看到黑屏。只有没有 Wayland 线索时
// 才按 X11 socket 判定。
func sessionType(display string) string {
	if waylandDetected() {
		return sessionWayland
	}
	if displayAvailable(display) {
		return sessionX11
	}
	return sessionNone
}

// waylandHint 生成 Wayland 采集端的提示文案（自检 hint 与错误哨兵共用一份口径）。
func waylandHint() string {
	const tail = `；随后把 [desktop] vnc_addr 指向该监听地址，并设置 auto_start_vnc = false`
	compositor := waylandCompositor()
	if strings.Compare(compositor, compositorGnome) == 0 {
		return `GNOME Wayland 不提供 VNC 采集通道：请在登录界面选择「GNOME on Xorg」会话，` +
			`或改用支持 VNC 的桌面/采集端` + tail
	}
	binary, command := captureWayvnc, `wayvnc 127.0.0.1 5900`
	if strings.Compare(compositor, compositorKDE) == 0 {
		binary, command = captureKrfb, `krfb`
	}
	if _, err := exec.LookPath(binary); err != nil {
		return `未检测到 Wayland 采集端 ` + binary + `：先安装（dnf/apt install ` + binary + `），` +
			`再在图形会话内执行 ` + command + tail
	}
	if env := waylandSessionEnv(); strings.Compare(env, ``) != 0 {
		return `在图形会话内执行 ` + command + `（` + env + `）` + tail
	}
	return `在图形会话内执行 ` + command + tail
}

// waylandCompositor 识别 Wayland 合成器进程名，识别不到返回空串。
func waylandCompositor() string {
	entries, err := os.ReadDir(`/proc`)
	if err != nil {
		return ``
	}
	for _, entry := range entries {
		if _, err := strconv.Atoi(entry.Name()); err != nil {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(`/proc`, entry.Name(), `comm`))
		if err != nil {
			continue
		}
		name := strings.TrimSpace(string(raw))
		if _, ok := waylandCompositors[name]; ok {
			return name
		}
	}
	return ``
}

// waylandSocket 返回会话的 Wayland socket 路径（跳过同目录的 .lock 等普通文件）。
func waylandSocket() string {
	matches, err := filepath.Glob(`/run/user/*/wayland-*`)
	if err != nil {
		return ``
	}
	for _, candidate := range matches {
		info, statErr := os.Stat(candidate)
		if statErr != nil || info.Mode()&os.ModeSocket == 0 {
			continue
		}
		return candidate
	}
	return ``
}

// waylandSessionEnv 拼装采集端所需的会话环境变量（找不到会话 socket 时返回空串）。
func waylandSessionEnv() string {
	socket := waylandSocket()
	if strings.Compare(socket, ``) == 0 {
		return ``
	}
	uid := filepath.Base(filepath.Dir(socket))
	return `XDG_RUNTIME_DIR=/run/user/` + uid + ` WAYLAND_DISPLAY=` + filepath.Base(socket)
}
