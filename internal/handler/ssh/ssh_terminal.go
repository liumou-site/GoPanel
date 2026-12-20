// ssh_terminal.go 宿主机 Web 终端域 gin 路由处理。
//
// 面板进程直接 fork PTY 运行本机 Shell（不依赖 sshd），经一次性票据鉴权
// 的 WebSocket 桥接到前端 xterm（协议与容器终端一致：二进制帧为终端数据，
// 文本帧为 resize 控制消息）。
//
// 访问来源管控（两条并列通道，命中任一即放行）：
//  1. 配置文件 [terminal] allow_ips 白名单（名单为空 = 该通道不放行任何来源）；
//  2. 可选的宿主机终端安全码（后台设置，摘要落 KV）：来源 IP 不在白名单时，
//     安全码校验通过即可放行，30 分钟内同一登录会话免重复输入。
//
// 未设置安全码时**强制回到白名单**：不存在任何「无凭据放行」的降级路径。
// 签发票据与建立 WS 两个入口都做准入判定；WS 端点只认票据（票据在签发时
// 已记录「是否由安全码放行」），避免重连时把安全码通道再挡一次。
package ssh

import (
	"errors"
	"net/http"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	"github.com/gin-gonic/gin"

	sshdata "cnb.cool/liumou178/GoPanel/internal/model/ssh"
	sshs "cnb.cool/liumou178/GoPanel/internal/service/ssh"
	"cnb.cool/liuyi178/library/response"
)

// HostTerminalTicket 宿主机终端票据响应。
type HostTerminalTicket struct {
	Ticket    string `json:"ticket"`     // 一次性连接票据（60 秒有效）
	ExpiresAt int64  `json:"expires_at"` // 票据过期时间（Unix 秒级时间戳）
}

// terminalAuthorized 当前请求是否可访问宿主机终端：
// 来源 IP 命中白名单，或本次登录会话已通过安全码校验（且已设置安全码）。
func terminalAuthorized(c *gin.Context) bool {
	if sshs.TerminalIPAllowed(c.ClientIP()) {
		return true
	}
	return sshs.TerminalSecurityPassed(terminalSession(c))
}

// terminalDenyReason 生成拒绝提示（白名单 + 安全码两条通道一起说明）。
func terminalDenyReason(clientIP string) string {
	reason := sshs.TerminalDenyReason(clientIP)
	if sshs.TerminalSecurityHasCode() {
		reason += `；本次登录会话也可输入宿主机终端安全码通过校验后访问`
	}
	return reason
}

// TerminalTicket 签发宿主机终端一次性票据。
//
// 来源 IP 不在白名单时，可通过 body 的 code 走安全码通道：
//   - 本次会话已通过校验 → 无需再次提交；
//   - 未通过 → 必须提交正确安全码，否则 403（提示需要安全码）。
//
// @Summary 签发宿主机终端票据
// @Description 签发一次性 WebSocket 终端票据（60 秒有效；仅 Linux root 宿主机安装可用）。准入：来源 IP 在 [terminal] allow_ips 白名单内，或提交正确的宿主机终端安全码（后台设置，通过后本会话 30 分钟内免重复输入）
// @Tags ssh
// @Accept json
// @Produce json
// @Param body body sshdata.TerminalSecurityVerifyRequest false "安全码（来源 IP 不在白名单时需要）"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "当前环境不支持"
// @Failure 403 {object} response.Response "来源 IP 不在白名单且未通过安全码校验"
// @Failure 429 {object} response.Response "安全码失败次数过多，暂时锁定"
// @Router /ssh/terminal_ticket [post]
func (h *Handler) TerminalTicket(c *gin.Context) {
	code, ok := bindTerminalSecurityCode(c)
	if !ok {
		return
	}
	ipAllowed := sshs.TerminalIPAllowed(c.ClientIP())
	if !ipAllowed && !terminalSecurityGate(c, code) {
		return
	}
	// byCode = 本次准入由安全码给出（IP 不在白名单）：WS 端点据此放行
	ticket, expires, err := sshs.IssueHostTerminalTicket(!ipAllowed)
	if err != nil {
		if errors.Is(err, sshs.ErrHostTerminalUnavailable) {
			response.BadRequest(c, err.Error())
			return
		}
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", HostTerminalTicket{Ticket: ticket, ExpiresAt: expires})
}

// Terminal WebSocket 宿主机终端（一次性票据鉴权，注册在免登录路由组）。
//
// @Summary 宿主机 WebSocket 终端
// @Description 通过一次性票据建立 WebSocket 通道并桥接本机 PTY Shell（不依赖 SSH 服务）。票据在签发时已完成准入判定（IP 白名单或安全码）
// @Tags ssh
// @Param ticket query string true "一次性连接票据"
// @Param cols query int false "终端列数（默认 80）"
// @Param rows query int false "终端行数（默认 24）"
// @Success 101 {string} string "切换为 WebSocket"
// @Failure 403 {string} string "票据无效、来源 IP 不在白名单且未通过安全码校验"
// @Router /ssh/terminal [get]
func (h *Handler) Terminal(c *gin.Context) {
	// 票据由安全码放行时不再要求 IP 命中白名单：准入判定已在签发时完成
	byCode := sshs.HostTerminalTicketByCode(c.Query(`ticket`))
	if !byCode && !terminalAuthorized(c) {
		response.ErrorResponse(c, http.StatusForbidden, terminalDenyReason(c.ClientIP()))
		return
	}
	if err := sshs.ServeHostTerminal(c.Writer, c.Request); err != nil {
		// WebSocket 已升级时无法再写响应；票据校验失败统一 403
		if c.Writer.Written() {
			return
		}
		response.ErrorResponse(c, http.StatusForbidden, err.Error())
	}
}

// TerminalAccess 返回终端访问管控信息（准入状态 / 白名单条目 / 安全码状态）。
//
// @Summary 宿主机终端访问管控信息
// @Description 返回当前客户端 IP 的准入状态、[terminal] allow_ips 生效名单与宿主机终端安全码状态（0.0.0.0 / :: 等任意来源条目被忽略并在 ignored_ips 中告知；白名单仅能经 shell 修改）
// @Tags ssh
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /ssh/terminal_access [get]
func (h *Handler) TerminalAccess(c *gin.Context) {
	clientIP := c.ClientIP()
	entries, ignored, configFile := sshs.TerminalAllowSnapshot()
	ipAllowed := sshs.TerminalIPAllowed(clientIP)
	hasCode := sshs.TerminalSecurityHasCode()
	verified := sshs.TerminalSecurityPassed(terminalSession(c))
	info := sshdata.TerminalAccessInfo{
		ClientIP:          clientIP,
		Allowed:           ipAllowed || verified,
		IPAllowed:         ipAllowed,
		ConfigFile:        configFile,
		AllowIPs:          entries,
		IgnoredIPs:        ignored,
		Configured:        len(entries) > 0,
		SecurityAvailable: true,
		SecurityCodeSet:   hasCode,
		SecurityVerified:  verified,
	}
	if !info.Allowed {
		info.Reason = terminalDenyReason(clientIP)
	}
	response.Success(c, "操作成功", info)
}

// RegisterPublic 注册免登录路由（宿主机 WebSocket 终端，一次性票据鉴权）。
func (h *Handler) RegisterPublic(g *gin.RouterGroup) {
	g.GET(`terminal`, h.Terminal)
}

// bindTerminalSecurityCode 解析可选的 body {security_code}；
// 无 body 时返回空串（不视为错误），JSON 非法时写 400 并返回 false。
func bindTerminalSecurityCode(c *gin.Context) (string, bool) {
	if c.Request.Body == nil || c.Request.ContentLength == 0 {
		return ``, true
	}
	var req sshdata.TerminalSecurityVerifyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return ``, false
	}
	return strings.TrimSpace(req.Code), true
}
