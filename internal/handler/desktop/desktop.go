// Package desktop 宿主机远程桌面域 gin 路由处理。
//
// 与宿主机终端（internal/handler/ssh/ssh_terminal.go）同构：
// 登录态接口签发一次性票据，WS 路由挂在免登录组但由票据鉴权；
// 访问准入复用 [terminal] allow_ips 白名单（桌面等价于坐在物理机前）。
// 桌面转发实现见 internal/service/desktop。
package desktop

import (
	"errors"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/middleware"
	desktopdata "cnb.cool/liumou178/GoPanel/internal/model/desktop"
	sshdata "cnb.cool/liumou178/GoPanel/internal/model/ssh"
	"cnb.cool/liuyi178/library/response"
	desktopsvc "cnb.cool/liumou178/GoPanel/internal/service/desktop"
	sshs "cnb.cool/liumou178/GoPanel/internal/service/ssh"
)

// Handler 远程桌面域路由处理器（无状态，包级服务函数）。
type Handler struct{}

// New 创建远程桌面处理器。
func New() *Handler { return &Handler{} }

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`status`, h.Status)
	g.GET(`access`, h.Access)
	g.GET(`config`, h.Config)
	g.POST(`config`, h.SaveConfig)
	g.POST(`reset-vnc-password`, h.ResetVNCPassword)
	g.POST(`ticket`, h.Ticket)
}

// desktopGuard 校验当前请求来源是否在终端白名单内，不在时写 403 响应并返回 false。
func desktopGuard(c *gin.Context) bool {
	if sshs.TerminalIPAllowed(c.ClientIP()) {
		return true
	}
	response.ErrorResponse(c, 403, sshs.TerminalDenyReason(c.ClientIP()))
	return false
}

// Status 远程桌面环境自检。
//
// @Summary 远程桌面环境自检
// @Description 返回运行环境 / X11 桌面 / x11vnc / guacd / 画面链路五项检查结果（依赖缺失时给出安装提示；画面链路用真实握手判断，容器化的 guacd 连不到采集端时在这一项报出原文）
// @Tags desktop
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /desktop/status [get]
func (h *Handler) Status(c *gin.Context) {
	response.Success(c, "操作成功", desktopsvc.Status())
}

// Access 远程桌面访问管控信息（与宿主机终端共用同一份白名单）。
//
// @Summary 远程桌面访问白名单信息
// @Description 返回当前客户端 IP 的准入状态与 [terminal] allow_ips 生效名单（白名单仅能经 shell 修改）
// @Tags desktop
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /desktop/access [get]
func (h *Handler) Access(c *gin.Context) {
	clientIP := c.ClientIP()
	entries, ignored, configFile := sshs.TerminalAllowSnapshot()
	ipAllowed := sshs.TerminalIPAllowed(clientIP)
	info := sshdata.TerminalAccessInfo{
		ClientIP:   clientIP,
		Allowed:    ipAllowed,
		IPAllowed:  ipAllowed,
		ConfigFile: configFile,
		AllowIPs:   entries,
		IgnoredIPs: ignored,
		Configured: len(entries) > 0,
		// 远程桌面只认白名单：宿主机终端安全码不覆盖这条链路
		SecurityAvailable: false,
	}
	if !info.Allowed {
		info.Reason = sshs.TerminalDenyReason(clientIP)
	}
	response.Success(c, "操作成功", info)
}

// Ticket 签发远程桌面一次性票据。
//
// @Summary 签发远程桌面票据
// @Description 签发一次性 WebSocket 票据（60 秒有效；需 Linux root 宿主机、X11 桌面、x11vnc 与 guacd ≥ 1.5.0，且画面链路真实握手通过；来源 IP 须在 [terminal] allow_ips 白名单内）
// @Tags desktop
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "当前环境不满足远程桌面条件"
// @Failure 403 {object} response.Response "来源 IP 不在终端白名单内"
// @Router /desktop/ticket [post]
func (h *Handler) Ticket(c *gin.Context) {
	if !desktopGuard(c) {
		return
	}
	ticket, expires, err := desktopsvc.IssueTicket(c.GetString(middleware.CtxUserID))
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", desktopdata.TicketResult{Ticket: ticket, ExpiresAt: expires})
}

// wsErrorStatus 把建连失败映射为 HTTP 状态码：票据类错误 403，其余按环境问题 400。
func wsErrorStatus(err error) int {
	if errors.Is(err, desktopsvc.ErrTicketInvalid) || errors.Is(err, desktopsvc.ErrTicketExpired) {
		return 403
	}
	return 400
}
