// ssh_terminal_security.go 宿主机终端安全码：状态 / 设置 / 校验。
//
// 三条硬规则（与 service/ssh/termsecurity.go 的分工）：
//  1. 安全码只是「白名单之外的另一条通道」，未设置时终端**强制**走 IP 白名单；
//  2. 修改已设置的安全码必须携带正确的旧码（防「拿到登录态就能换码」）；
//  3. 首次设置要求来源 IP 命中白名单 —— 否则任何登录用户都能在任意 IP 上
//     先设一枚自己知道的安全码，白名单就形同虚设。
package ssh

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/middleware"
	sshdata "cnb.cool/liumou178/GoPanel/internal/model/ssh"
	sshs "cnb.cool/liumou178/GoPanel/internal/service/ssh"
	"cnb.cool/liuyi178/library/response"
)

// terminalSession 安全码门禁的会话标识：优先登录用户 ID（同一次登录的所有
// 终端操作共享一个免输窗口），回退到 Bearer / Cookie 令牌（如 API Key 调用）。
func terminalSession(c *gin.Context) string {
	if uid := strings.TrimSpace(c.GetString(middleware.CtxUserID)); strings.Compare(uid, ``) != 0 {
		return `user:` + uid
	}
	auth := strings.TrimSpace(c.GetHeader(`Authorization`))
	if strings.Compare(auth, ``) != 0 {
		return `auth:` + strings.TrimPrefix(strings.TrimPrefix(auth, `Bearer `), `bearer `)
	}
	if cookie, err := c.Request.Cookie(`gopanel-admin-token`); err == nil {
		return `cookie:` + strings.TrimSpace(cookie.Value)
	}
	return ``
}

// terminalAttemptKey 安全码失败计数的来源标识（会话 + 来源 IP）：
// 按两者组合计数，避免同一会话换 IP、或同一 IP 换会话就重置计数。
func terminalAttemptKey(c *gin.Context) string {
	session := terminalSession(c)
	if strings.Compare(session, ``) == 0 {
		session = `anonymous`
	}
	return session + `@` + c.ClientIP()
}

// terminalSecurityGate 判定「安全码通道」是否放行。
// 放行返回 true；否则写入对应错误响应（403 / 429）并返回 false。
func terminalSecurityGate(c *gin.Context, code string) bool {
	if !sshs.TerminalSecurityHasCode() {
		// 未设置安全码：不存在任何绕过白名单的通道（需求要求强制回落白名单）
		response.ErrorResponse(c, http.StatusForbidden, terminalDenyReason(c.ClientIP()))
		return false
	}
	session := terminalSession(c)
	if sshs.TerminalSecurityPassed(session) {
		return true
	}
	attemptKey := terminalAttemptKey(c)
	if sshs.TerminalAttemptBlocked(attemptKey) {
		remain := sshs.TerminalAttemptRemain(attemptKey)
		response.ErrorResponse(c, http.StatusTooManyRequests,
			fmt.Sprintf(`安全码校验失败次数过多，请 %d 分钟后再试`, remain/60+1))
		return false
	}
	code = strings.TrimSpace(code)
	if strings.Compare(code, ``) == 0 {
		response.ErrorResponse(c, http.StatusForbidden,
			fmt.Sprintf(`当前 IP %s 不在宿主机终端白名单内，请输入宿主机终端安全码`, c.ClientIP()))
		return false
	}
	if err := sshs.VerifyTerminalSecurityCode(code); err != nil {
		sshs.NoteTerminalAttempt(attemptKey, false)
		if errors.Is(err, sshs.ErrTerminalSecurityWrong) {
			response.ErrorResponse(c, http.StatusForbidden, `宿主机终端安全码不正确`)
			return false
		}
		_ = c.Error(err)
		response.ServerError(c, "安全码校验失败: "+err.Error())
		return false
	}
	sshs.NoteTerminalAttempt(attemptKey, true)
	sshs.MarkTerminalGatePassed(session)
	return true
}

// TerminalSecurity 宿主机终端安全码状态。
//
// @Summary 宿主机终端安全码状态
// @Description 返回是否已设置安全码、本次会话是否已通过校验、以及当前请求是否需要输入安全码
// @Tags ssh
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /ssh/terminal_security [get]
func (h *Handler) TerminalSecurity(c *gin.Context) {
	state := sshs.TerminalSecurityState()
	state.Verified = sshs.TerminalSecurityPassed(terminalSession(c))
	state.Required = state.HasCode && !state.Verified && !sshs.TerminalIPAllowed(c.ClientIP())
	response.Success(c, "操作成功", state)
}

// TerminalSecurityVerify 校验宿主机终端安全码（通过后本次会话 30 分钟免重复输入）。
//
// @Summary 校验宿主机终端安全码
// @Description 校验安全码；通过后本次登录会话 30 分钟内可免重复输入（失败次数过多会临时锁定）
// @Tags ssh
// @Accept json
// @Produce json
// @Param body body sshdata.TerminalSecurityVerifyRequest true "安全码"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "尚未设置安全码"
// @Failure 403 {object} response.Response "安全码不正确"
// @Failure 429 {object} response.Response "失败次数过多，暂时锁定"
// @Router /ssh/terminal_security/verify [post]
func (h *Handler) TerminalSecurityVerify(c *gin.Context) {
	var req sshdata.TerminalSecurityVerifyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	session := terminalSession(c)
	attemptKey := terminalAttemptKey(c)
	if sshs.TerminalAttemptBlocked(attemptKey) {
		remain := sshs.TerminalAttemptRemain(attemptKey)
		response.ErrorResponse(c, http.StatusTooManyRequests,
			fmt.Sprintf(`安全码校验失败次数过多，请 %d 分钟后再试`, remain/60+1))
		return
	}
	if err := sshs.VerifyTerminalSecurityCode(req.Code); err != nil {
		switch {
		case errors.Is(err, sshs.ErrTerminalSecurityNotSet):
			response.BadRequest(c, `尚未设置宿主机终端安全码，当前只能通过 IP 白名单访问终端`)
		case errors.Is(err, sshs.ErrTerminalSecurityWrong):
			sshs.NoteTerminalAttempt(attemptKey, false)
			response.ErrorResponse(c, http.StatusForbidden, `宿主机终端安全码不正确`)
		default:
			_ = c.Error(err)
			response.ServerError(c, "安全码校验失败: "+err.Error())
		}
		return
	}
	sshs.NoteTerminalAttempt(attemptKey, true)
	sshs.MarkTerminalGatePassed(session)
	response.Success(c, "操作成功", sshdata.TerminalSecurityStatus{HasCode: true, Verified: true})
}

// TerminalSecuritySet 首次设置或修改宿主机终端安全码。
//
// @Summary 设置宿主机终端安全码
// @Description 首次设置要求来源 IP 在终端白名单内；修改已设置的安全码必须提交正确的旧码。仅保存加盐摘要，无法找回；忘记旧码请用命令行 -rsc 重置
// @Tags ssh
// @Accept json
// @Produce json
// @Param body body sshdata.TerminalSecuritySetRequest true "新安全码与（修改时的）旧安全码"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "安全码长度不合法"
// @Failure 403 {object} response.Response "旧安全码不正确 / 首次设置来源不在白名单"
// @Router /ssh/terminal_security [post]
func (h *Handler) TerminalSecuritySet(c *gin.Context) {
	var req sshdata.TerminalSecuritySetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	// 首次设置必须在白名单来源上操作：否则白名单被「先设码再绕行」直接击穿
	if !sshs.TerminalSecurityHasCode() && !sshs.TerminalIPAllowed(c.ClientIP()) {
		response.ErrorResponse(c, http.StatusForbidden,
			`首次设置安全码要求来源 IP 在终端白名单内：请先登录宿主机 shell 把当前 IP 加入 `+
				`[terminal] allow_ips，或使用命令行 -rsc=<新安全码> 直接设置`)
		return
	}
	view, err := sshs.SetTerminalSecurityCode(req.Code, req.OldCode)
	if err != nil {
		switch {
		case errors.Is(err, sshs.ErrTerminalSecurityInvalid):
			response.BadRequest(c, `安全码长度需为 4-64 位`)
		case errors.Is(err, sshs.ErrTerminalSecurityWrong):
			response.ErrorResponse(c, http.StatusForbidden, `旧安全码不正确`)
		case errors.Is(err, sshs.ErrTerminalSecurityNotSet):
			// 极端边界：检查与写入之间被命令行重置，按「重新提交」处理
			response.ErrorResponse(c, http.StatusConflict, `安全码状态已变化，请刷新后重试`)
		default:
			_ = c.Error(err)
			response.ServerError(c, "设置安全码失败: "+err.Error())
		}
		return
	}
	// 设置成功即视为本次会话已通过校验，避免刚设完又被要求输入一次
	sshs.MarkTerminalGatePassed(terminalSession(c))
	state := *view
	state.Verified = true
	response.Success(c, "操作成功", state)
}
