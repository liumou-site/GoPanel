package auth

// 登录接口：验证码 → SM2 解密 → 账号密码 → 会话 + 令牌。
//
// 从 auth.go 拆出：验证码校验改为按结论分流文案后，原文件超出仓库行数约定。
// 安全入口校验统一由中间件 middleware.EntranceGuard 承担（启用时未携带正确
// 入口的请求在到达本 handler 前即被拦截），此处不重复判断。

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/auth"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	authdata "cnb.cool/liumou178/GoPanel/internal/model/auth"
	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liumou178/GoPanel/internal/requestid"
	authsvc "cnb.cool/liumou178/GoPanel/internal/service/auth"
	"cnb.cool/liumou178/GoPanel/internal/service/loginlock"
	"cnb.cool/liumou178/GoPanel/internal/service/operationlog"
	"cnb.cool/liumou178/GoPanel/internal/service/safeentry"
	"cnb.cool/liuyi178/library/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// Login 登录：验证码 → SM2 解密 → 账号密码 → 会话 + 令牌。
//
// @Summary 登录
// @Description 账号密码登录。pass 为 SM2 加密后的密码密文（hex），验证码按 captchaId/code 提交；成功后返回 token、username、name 并回写 SecurityEntrance Cookie。同一 IP 连续失败达阈值（默认 3 次）返回 429 锁定
// @Tags auth
// @Accept json
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数错误、验证码错误/已失效或缺少数据库配置"
// @Failure 401 {object} response.Response "账号或密码错误"
// @Failure 429 {object} response.Response "登录失败次数过多，IP 已被锁定"
// @Failure 503 {object} response.Response "验证码服务不可用，密码登录已关闭"
// @Router /login [post]
func (h *Handler) Login(c *gin.Context) {
	ip := c.ClientIP()
	// IP 锁定门禁：连续失败达阈值的客户端 IP 直接 429（与 swagger 契约一致）
	if loginlock.LoginLock.IsLocked(ip) {
		// 锁定期内的每一次尝试都留痕：日志里能看出「爆破还在继续」，
		// 这是判断要不要进一步封禁、还是误锁了正常用户的主要依据
		remaining := loginlock.LoginLock.State(ip).Remaining()
		logger.Warn(`登录被拒：客户端 IP 处于锁定期`,
			zap.String(`client_ip`, ip),
			zap.Duration(`lock_remaining`, remaining),
			zap.String(`request_id`, requestid.FromContext(c)))
		// 锁定期内的每次尝试都落审计：连成串的「锁定拦截」记录就是爆破仍在
		// 继续的证据（也用来判断是不是误锁了正常用户）
		recordLoginEvent(c, authdata.LoginEventParams{
			Category: ngingdata.OperationCategoryBlock,
			Action:   ngingdata.OperationActionBlockLock,
			Status:   http.StatusTooManyRequests,
			Message:  `客户端 IP 处于登录锁定期，剩余 ` + remaining.Round(time.Second).String(),
		})
		response.ErrorResponse(c, http.StatusTooManyRequests, "登录失败次数过多，IP 已被锁定，请稍后再试")
		return
	}
	var req authdata.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if !allowLoginAccount(c, &req, ip) {
		return
	}
	accountKey := ip + `|` + strings.ToLower(strings.TrimSpace(req.User))
	// 验证码是登录硬前置：不接受「不带 captchaId 就跳过」的路径，否则
	// 脚本只要省略字段即可绕过图形验证码，IP 锁定成为唯一的暴力破解成本。
	// 验证码依赖不可用时同样拒绝密码登录（fail-closed），绝不降级为免验证码；
	// API Key 走独立的 AuthRequired 链路，不受此开关影响。
	if h.captcha == nil {
		rejectCaptcha(c, &req, ip, auth.VerifyUnavailable)
		return
	}
	if res := h.captcha.VerifyDetail(req.CaptchaID, req.Code); res != auth.VerifyOK {
		rejectCaptcha(c, &req, ip, res)
		return
	}
	password, err := auth.SM2DecryptPassword(req.Pass, c.GetHeader(`User-Agent`), time.Now())
	if err != nil {
		// 密文异常不区分细节（日志留痕即可），对外统一参数错误
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	u, err := h.login.Login(req.User, password)
	if err != nil {
		// 记录一次登录失败（达到阈值自动锁定，锁定期间进入时已在门禁处 429）
		state := loginlock.LoginLock.Failure(ip)
		msg := "用户名或密码错误"
		reason := `用户名或密码错误`
		if errors.Is(err, authsvc.ErrUserDisabled) {
			msg = "账号已被禁用"
			reason = `账号已被禁用`
		}
		// 登录失败是安全审计的核心事件，必须能回答「谁、什么时间、从哪个 IP、
		// 尝试登录哪个账号、失败到第几次、有没有触发锁定」。**不记录口令**。
		logger.Warn(`登录失败`,
			zap.String(`username`, req.User),
			zap.String(`client_ip`, ip),
			zap.String(`reason`, reason),
			zap.Int(`fail_count`, state.Failures),
			zap.Bool(`locked`, state.Locked()),
			zap.String(`request_id`, requestid.FromContext(c)))
		// 失败原因 + 累计次数 + 是否触发锁定，一条记录回答「这次失败有多严重」
		failMsg := reason + `（累计失败 ` + strconv.Itoa(state.Failures) + ` 次`
		if state.Locked() {
			failMsg += `，已触发锁定）`
		} else {
			failMsg += `）`
		}
		loginStatus := http.StatusUnauthorized
		if state.Locked() {
			loginStatus = http.StatusTooManyRequests
		}
		recordLoginEvent(c, authdata.LoginEventParams{
			Category: ngingdata.OperationCategoryLogin,
			Action:   ngingdata.OperationActionLoginFail,
			Username: req.User,
			Status:   loginStatus,
			Message:  failMsg,
		})
		if state.Locked() {
			response.ErrorResponse(c, http.StatusTooManyRequests, "登录失败次数过多，IP 已被锁定，请稍后再试")
			return
		}
		response.ErrorResponse(c, http.StatusUnauthorized, msg)
		return
	}
	// 登录成功：清零该 IP 的失败计数与账号维度限流计数
	loginlock.LoginLock.Reset(ip)
	loginAccountLimiter.Reset(accountKey)
	// 成功事件同样留痕：排障时「某个账号在什么时候从哪个 IP 登录过」，
	// 与失败记录同等重要（异常时间/异常来源的登录是入侵排查的起点）。
	logger.Info(`登录成功`,
		zap.String(`username`, u.Username),
		zap.String(`client_ip`, ip),
		zap.String(`request_id`, requestid.FromContext(c)))
	recordLoginEvent(c, authdata.LoginEventParams{
		Category: ngingdata.OperationCategoryLogin,
		Action:   ngingdata.OperationActionLogin,
		Username: u.Username,
		Status:   http.StatusOK,
		Message:  `登录成功`,
	})
	h.session.SetUser(c.Request, u.Username, u.AuthVersion, u)
	token := h.tokens.IssueWithVersion(u.Username, u.AuthVersion)
	if strings.Compare(token, ``) == 0 {
		httperr.Failure(c, "登录令牌生成失败", err)
		return
	}
	// 登录成功回写安全入口 Cookie（1Panel 同款），后续请求可免头校验
	if safeentry.SafeEntry.Enabled() {
		if entry := safeentry.SafeEntry.Path(); strings.Compare(entry, ``) != 0 {
			setEntranceCookie(c, entry, h.cfg.Server.CookieSecure)
		}
	}
	response.Success(c, "操作成功", authdata.LoginResponse{
		Token:    token,
		Username: u.Username,
		Name:     u.Username,
	})
}

// rejectCaptcha 记录验证码失败原因并按结论回写 400。
//
// 「已失效」与「答错」必须分开：升级/重启会清空进程内存里的答案，用户盯着
// 图上正确的数字反复输入也永远失败；只回一句「验证码错误」他无从自救，
// 而明确提示「刷新验证码」后第二次提交即可通过。
// 日志只记结论与账号/IP/请求号，**不记录验证码与口令**。
func rejectCaptcha(c *gin.Context, req *authdata.LoginRequest, ip string, res auth.VerifyResult) {
	msg := "验证码错误"
	reason := `验证码错误`
	if res == auth.VerifyUnavailable {
		reason = `验证码服务不可用，密码登录已关闭`
		logger.Error(`登录被拒：`+reason,
			zap.String(`username`, req.User),
			zap.String(`client_ip`, ip),
			zap.String(`request_id`, requestid.FromContext(c)))
		recordLoginEvent(c, authdata.LoginEventParams{
			Category: ngingdata.OperationCategoryLogin,
			Action:   ngingdata.OperationActionLoginFail,
			Username: req.User,
			Status:   http.StatusServiceUnavailable,
			Message:  reason,
		})
		response.ErrorResponse(c, http.StatusServiceUnavailable, reason)
		return
	}
	switch res {
	case auth.VerifyNoCode:
		msg, reason = "请输入验证码", `未填写验证码`
	case auth.VerifyExpired:
		msg, reason = "验证码已失效，请刷新验证码后重试", `验证码已失效`
	}
	logger.Warn(`登录失败：`+reason,
		zap.String(`username`, req.User),
		zap.String(`client_ip`, ip),
		zap.String(`request_id`, requestid.FromContext(c)))
	recordLoginEvent(c, authdata.LoginEventParams{
		Category: ngingdata.OperationCategoryLogin,
		Action:   ngingdata.OperationActionLoginFail,
		Username: req.User,
		Status:   http.StatusBadRequest,
		Message:  reason,
	})
	response.BadRequest(c, msg)
}

// recordLoginEvent 把登录链路事件写入操作日志（成功 / 失败 / 拦截）。
//
// 登录接口不走写操作采集中间件（SkipPath 已排除），所有留痕都在这里：
// 审计需要看到「谁、从哪个 IP、尝试了什么账号、结果如何」，但**绝不记录
// 口令与验证码正文**。
func recordLoginEvent(c *gin.Context, p authdata.LoginEventParams) {
	operationlog.Svc().Record(operationlog.Entry{
		Category:  p.Category,
		Action:    p.Action,
		UserID:    p.Username,
		Method:    c.Request.Method,
		Path:      `/api/auth/login`,
		Status:    p.Status,
		Message:   p.Message,
		IP:        c.ClientIP(),
		UserAgent: c.Request.UserAgent(),
		RequestID: requestid.FromContext(c),
	})
}
