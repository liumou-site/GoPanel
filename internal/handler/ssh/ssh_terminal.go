// ssh_terminal.go 宿主机 Web 终端域 gin 路由处理。
//
// 面板进程直接 fork PTY 运行本机 Shell（不依赖 sshd），经一次性票据鉴权
// 的 WebSocket 桥接到前端 xterm（协议与容器终端一致：二进制帧为终端数据，
// 文本帧为 resize 控制消息）。
package ssh

import (
	"errors"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou.site/GoPanel/internal/response"
	sshs "cnb.cool/liumou.site/GoPanel/internal/service/ssh"
)

// HostTerminalTicket 宿主机终端票据响应。
type HostTerminalTicket struct {
	Ticket    string `json:"ticket"`     // 一次性连接票据（60 秒有效）
	ExpiresAt int64  `json:"expires_at"` // 票据过期时间（Unix 秒级时间戳）
}

// TerminalTicket 签发宿主机终端一次性票据。
//
// @Summary 签发宿主机终端票据
// @Description 签发一次性 WebSocket 终端票据（60 秒有效；仅 Linux root 宿主机安装可用）
// @Tags ssh
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "当前环境不支持"
// @Router /ssh/terminal_ticket [post]
func (h *Handler) TerminalTicket(c *gin.Context) {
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
// @Description 通过一次性票据建立 WebSocket 通道并桥接本机 PTY Shell（不依赖 SSH 服务）
// @Tags ssh
// @Param ticket query string true "一次性连接票据"
// @Param cols query int false "终端列数（默认 80）"
// @Param rows query int false "终端行数（默认 24）"
// @Success 101 {string} string "切换为 WebSocket"
// @Router /ssh/terminal [get]
func (h *Handler) Terminal(c *gin.Context) {
	if err := sshs.ServeHostTerminal(c.Writer, c.Request); err != nil {
		// WebSocket 已升级时无法再写响应；票据校验失败统一 403
		if c.Writer.Written() {
			return
		}
		response.Error(c, 403, err.Error())
	}
}

// RegisterPublic 注册免登录路由（宿主机 WebSocket 终端，一次性票据鉴权）。
func (h *Handler) RegisterPublic(g *gin.RouterGroup) {
	g.GET(`terminal`, h.Terminal)
}
