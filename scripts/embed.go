// Package scripts 把宿主机可直接执行的适配脚本嵌入面板二进制。
//
// 单文件交付是面板的既定口径（管理端 SPA 以同一模式嵌入 frontend 包）：
// 离线环境拿不到外网 raw 地址时，脚本随面板二进制一起到场 —— 管理页的
// 「下载适配脚本」入口（GET /desktop/setup/script/:kind，见
// internal/handler/desktop/desktop_setup.go）直接把脚本原文发给浏览器，
// 拷到目标宿主机即可执行。
//
// 嵌入是编译期行为：脚本源码就放在本包目录（scripts/desktop-setup-*.sh），
// 仓库脚本与嵌入产物是同一批文件，不存在「复制进 embed 目录再编译」的
// 同步步骤，构建流水线也无需为嵌入做任何准备 —— 嵌入失败会在 go build
// 时直接报错，不会被静默跳过。
//
// 本包只做「嵌入 + 取出」，不依赖 HTTP 框架；脚本内容本身见各 .sh 头部注释。
package scripts

import (
	"embed"
	"errors"
)

// desktopSetupFS 嵌入远程桌面适配脚本（仓库 scripts/ 下与本包同目录）。
//
//go:embed desktop-setup-x11.sh desktop-setup-wayland.sh
var desktopSetupFS embed.FS

// 脚本文件名：HTTP 下载的 filename 与 Release 附件名（dist/ 下）共用这一份。
const (
	FileX11     = `desktop-setup-x11.sh`
	FileWayland = `desktop-setup-wayland.sh`
)

// ErrScriptNotFound 未知脚本类型（只提供 x11 / wayland 两种会话的适配脚本）。
var ErrScriptNotFound = errors.New(`未知的适配脚本类型（仅支持 x11 / wayland）`)

// SetupScript 按类型取出适配脚本：返回下载文件名与脚本原文。
//
// kind 取值 x11 / wayland，对应两种桌面会话环境（X11：xorg + lightdm +
// XFCE4 + x11vnc；Wayland：wlroots 或 KDE 栈 + 会话内采集端）。
func SetupScript(kind string) (name, content string, err error) {
	switch kind {
	case `x11`:
		name = FileX11
	case `wayland`:
		name = FileWayland
	default:
		return ``, ``, ErrScriptNotFound
	}
	raw, readErr := desktopSetupFS.ReadFile(name)
	if readErr != nil {
		return ``, ``, readErr // 嵌入产物缺失属编译期错误，运行期兜底仍按失败处理
	}
	return name, string(raw), nil
}
