// ssh_terminal.go 宿主机 Web 终端域 gin 路由处理。
//
// 面板进程直接 fork PTY 运行本机 Shell（不依赖 sshd），经一次性票据鉴权
// 的 WebSocket 桥接到前端 xterm（协议与容器终端一致：二进制帧为终端数据，
// 文本帧为 resize 控制消息）。
//
// 访问来源管控：终端等价 root Shell，签发票据与建立 WS 两个入口都按
// 配置文件 [terminal] allow_ips 白名单拦截（名单为空 = 全部拒绝）；
// 白名单只能登录宿主机 shell 修改，网页端不提供修改入口。
package ssh

import (
	"errors"

	"github.com/gin-gonic/gin"

	sshdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/ssh"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	sshs "cnb.cool/liumou_site/Panel/GoPanel/internal/service/ssh"
)

// HostTerminalTicket 宿主机终端票据响应。
type HostTerminalTicket struct {
	Ticket    string `json:"ticket"`     // 一次性连接票据（60 秒有效）
	ExpiresAt int64  `json:"expires_at"` // 票据过期时间（Unix 秒级时间戳）
}

// terminalGuard 校验当前请求来源是否在终端白名单内，不在时写 403 响应并返回 false。
func terminalGuard(c *gin.Context) bool {
	if sshs.TerminalIPAllowed(c.ClientIP()) {
		return true
	}
	response.Error(c, 403, sshs.TerminalDenyReason(c.ClientIP()))
	return false
}

// TerminalTicket 签发宿主机终端一次性票据。
//
// @Summary 签发宿主机终端票据
// @Description 签发一次性 WebSocket 终端票据（60 秒有效；仅 Linux root 宿主机安装可用；来源 IP 须在 [terminal] allow_ips 白名单内）
// @Tags ssh
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "当前环境不支持"
// @Failure 403 {object} response.Body "来源 IP 不在终端白名单内"
// @Router /ssh/terminal_ticket [post]
func (h *Handler) TerminalTicket(c *gin.Context) {
	if !terminalGuard(c) {
		return
	}
	ticket, expires, err := sshs.IssueHostTerminalTicket()
	if err != nil {
		if errors.Is(err, sshs.ErrHostTerminalUnavailable) {
			response.BadRequest(c, err.Error())
			return
		}
		response.ServerError(c, "签发终端票据失败: "+err.Error())
		return
	}
	response.OK(c, HostTerminalTicket{Ticket: ticket, ExpiresAt: expires})
}

// Terminal WebSocket 宿主机终端（一次性票据鉴权，注册在免登录路由组）。
//
// @Summary 宿主机 WebSocket 终端
// @Description 通过一次性票据建立 WebSocket 通道并桥接本机 PTY Shell（不依赖 SSH 服务；来源 IP 须在白名单内）
// @Tags ssh
// @Param ticket query string true "一次性连接票据"
// @Param cols query int false "终端列数（默认 80）"
// @Param rows query int false "终端行数（默认 24）"
// @Success 101 {string} string "切换为 WebSocket"
// @Failure 403 {string} string "来源 IP 不在终端白名单内"
// @Router /ssh/terminal [get]
func (h *Handler) Terminal(c *gin.Context) {
	if !terminalGuard(c) {
		return
	}
	if err := sshs.ServeHostTerminal(c.Writer, c.Request); err != nil {
		// WebSocket 已升级时无法再写响应；票据校验失败统一 403
		if c.Writer.Written() {
			return
		}
		response.Error(c, 403, err.Error())
	}
}

// TerminalAccess 返回终端访问管控信息（当前 IP 准入状态 / 白名单条目 / 配置文件路径）。
//
// @Summary 宿主机终端访问白名单信息
// @Description 返回当前客户端 IP 的准入状态与 [terminal] allow_ips 生效名单（0.0.0.0 / :: 等任意来源条目被忽略并在 ignored_ips 中告知；白名单仅能经 shell 修改）
// @Tags ssh
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /ssh/terminal_access [get]
func (h *Handler) TerminalAccess(c *gin.Context) {
	clientIP := c.ClientIP()
	entries, ignored, configFile := sshs.TerminalAllowSnapshot()
	info := sshdata.TerminalAccessInfo{
		ClientIP:   clientIP,
		Allowed:    sshs.TerminalIPAllowed(clientIP),
		ConfigFile: configFile,
		AllowIPs:   entries,
		IgnoredIPs: ignored,
		Configured: len(entries) > 0,
	}
	if !info.Allowed {
		info.Reason = sshs.TerminalDenyReason(clientIP)
	}
	response.OK(c, info)
}

// RegisterPublic 注册免登录路由（宿主机 WebSocket 终端，一次性票据鉴权）。
func (h *Handler) RegisterPublic(g *gin.RouterGroup) {
	g.GET(`terminal`, h.Terminal)
}
