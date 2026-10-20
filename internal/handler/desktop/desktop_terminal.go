// desktop_terminal.go 远程桌面 WebSocket 入口（一次性票据鉴权）。
//
// 浏览器 WebSocket 无法携带 Authorization 头，因此 WS 路由注册在免登录组，
// 由一次性短时效票据完成鉴权；仍挂在 api 组下维持 EntranceGuard 安全入口约束，
// 并与宿主机终端一样先过后端白名单（terminalGuard 同款）。
package desktop

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	desktopsvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/desktop"
)

// WS 远程桌面 WebSocket（一次性票据鉴权，注册在免登录路由组）。
//
// @Summary 远程桌面 WebSocket
// @Description 通过一次性票据建立 WebSocket 通道，服务端完成 guacd 握手后转发宿主机 X11 桌面画面与键鼠/剪贴板事件
// @Tags desktop
// @Produce json
// @Param ticket query string true "一次性连接票据"
// @Param width query int false "初始画布宽度（640–4096，默认 1280）"
// @Param height query int false "初始画布高度（640–4096，默认 800）"
// @Param dpi query int false "分辨率（96–192，默认 96）"
// @Success 101 {string} string "切换为 WebSocket"
// @Failure 400 {string} string "当前环境不满足远程桌面条件"
// @Failure 403 {string} string "票据无效 / 来源 IP 不在白名单内"
// @Router /desktop/ws [get]
func (h *Handler) WS(c *gin.Context) {
	if !desktopGuard(c) {
		return
	}
	if err := desktopsvc.Serve(c.Writer, c.Request); err != nil {
		// WebSocket 已升级时无法再写响应
		if c.Writer.Written() {
			return
		}
		response.Error(c, wsErrorStatus(err), err.Error())
	}
}

// RegisterPublic 注册免登录路由（远程桌面 WebSocket，一次性票据鉴权）。
func (h *Handler) RegisterPublic(g *gin.RouterGroup) {
	g.GET(`ws`, h.WS)
}
