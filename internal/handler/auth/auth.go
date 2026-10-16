// Package auth 登录/入口相关 gin 路由处理。
//
// 契约对齐新前端（frontend/management/src/api/auth.ts + AuthContext）：
//   - GET  /auth/entry            入口状态（安全入口 + 安装状态 + 数据库状态）
//   - GET  /auth/captcha          图形验证码（captchaType/captchaName/captchaIdent/captchaID/captchaURL/image）
//   - GET  /auth/sm2-key          SM2 公钥 + 环境密钥（登录密码加密）
//   - GET  /auth/login-bg         登录页背景（未配置时返回 on=false）
//   - GET  /auth/oauth_providers  第三方登录提供商（未启用时返回空列表）
//   - GET  /auth/safe-entry-guide 安全入口引导页文案
//   - POST /login                 登录（user/pass[SM2 密文]/captchaId/code → token）
//   - POST /logout                登出（吊销令牌 + 销毁会话）
//
// 安全入口：URL 前缀拦截与登录校验统一由中间件 middleware.EntranceGuard 承担
// （对齐 1Panel 校验语义：请求头 EntranceCode / Cookie SecurityEntrance，均 base64）；
// 本 handler 仅在登录成功时回写 SecurityEntrance Cookie，供后续请求免头校验。
package auth

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/auth"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/config"
	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/middleware"
	authdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/auth"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/requestid"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	authsvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/auth"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/loginlock"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/safeentry"
	setupsvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/setup"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// Handler 登录域路由处理器。
type Handler struct {
	login   *authsvc.LoginService // 登录业务服务（账号校验、SM2 解密）
	session *auth.SessionManager  // 会话管理器（设置/销毁当前用户会话）
	tokens  *auth.TokenManager    // 令牌管理器（签发/吊销 JWT）
	captcha *auth.Captcha         // 图形验证码生成与校验
	setup   *setupsvc.Service     // 安装向导服务（判断是否已初始化）
	cfg     *config.Config        // 全局配置（读取环境密钥等）
}

// NewParams 登录域处理器依赖（按参数个数规范封装，调用方在 server 装配时构造）。
type NewParams struct {
	Login   *authsvc.LoginService // 登录业务服务
	Session *auth.SessionManager  // 会话管理器
	Tokens  *auth.TokenManager    // 令牌管理器
	Captcha *auth.Captcha         // 图形验证码
	Setup   *setupsvc.Service     // 安装向导服务
	Cfg     *config.Config        // 全局配置
}

// New 创建登录域处理器。
func New(p NewParams) *Handler {
	return &Handler{login: p.Login, session: p.Session, tokens: p.Tokens, captcha: p.Captcha, setup: p.Setup, cfg: p.Cfg}
}

// Register 注册路由。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.POST(`/login`, h.Login)
	g.POST(`/logout`, h.Logout)

	authg := g.Group(`/auth`)
	authg.GET(`/entry`, h.Entry)
	authg.GET(`/captcha`, h.Captcha)
	authg.GET(`/sm2-key`, h.SM2Key)
	authg.GET(`/login-bg`, h.LoginBg)
	authg.GET(`/login-bg/image`, h.LoginBgImage)
	authg.GET(`/oauth_providers`, h.OAuthProviders)
	authg.GET(`/safe-entry-guide`, h.SafeEntryGuide)
}

// Captcha 图形验证码（新前端契约）。
//
// @Summary 获取验证码
// @Description 生成全新的验证码ID并返回验证码信息。响应 data：captchaID（按 captchaIdent 字段名回传）、captchaIdent（ID 在表单中的字段名）、captchaName（验证码输入框字段名）、captchaType（类型）、captchaURL（图片地址，image 缺失时的回退）、image（base64 data URL，可直接渲染）
// @Tags auth
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Failure 500 {object} response.Body "验证码生成失败"
// @Router /auth/captcha [get]
func (h *Handler) Captcha(c *gin.Context) {
	id, b64, err := h.captcha.Generate()
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "验证码生成失败")
		return
	}
	image := b64
	if !strings.HasPrefix(b64, `data:`) {
		image = `data:image/png;base64,` + b64
	}
	response.OK(c, authdata.CaptchaResponse{
		CaptchaType:  `default`,
		CaptchaName:  `code`,
		CaptchaIdent: `captchaId`,
		CaptchaID:    id,
		CaptchaURL:   fmt.Sprintf(`/captcha/%s.png`, id),
		Image:        image,
	})
}

// SM2Key SM2 公钥与环境密钥（登录页加密密码用）。
//
// @Summary 获取SM2公钥
// @Description 返回 SM2 公钥（hex）与环境密钥，前端提交登录前用其对密码加密（登录请求体 pass 为密文）
// @Tags auth
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /auth/sm2-key [get]
func (h *Handler) SM2Key(c *gin.Context) {
	pub, err := auth.SM2PublicKeyHex()
	if err != nil {
		response.ServerError(c, `加密服务不可用，请稍后重试`)
		return
	}
	response.OK(c, authdata.SM2KeyResponse{
		PublicKey: pub,
		EnvKey:    auth.SM2EnvKey(c.GetHeader(`User-Agent`)),
	})
}

// OAuthProviders 第三方登录提供商（当前未启用，返回空列表）。
//
// @Summary 第三方登录提供商
// @Description 返回已启用的 OAuth2 登录提供商列表（name/title/url）；未启用时返回空数组
// @Tags auth
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /auth/oauth_providers [get]
func (h *Handler) OAuthProviders(c *gin.Context) {
	response.OK(c, []any{})
}

// Login 登录：验证码 → SM2 解密 → 账号密码 → 会话 + 令牌。
// 安全入口校验已由中间件 middleware.EntranceGuard 统一执行（启用时未携带
// 正确入口的请求在到达本 handler 前即被拦截）。
//
// @Summary 登录
// @Description 账号密码登录。pass 为 SM2 加密后的密码密文（hex），验证码按 captchaId/code 提交；成功后返回 token、username、name 并回写 SecurityEntrance Cookie。同一 IP 连续失败达阈值（默认 3 次）返回 429 锁定
// @Tags auth
// @Accept json
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "参数错误或缺少数据库配置"
// @Failure 401 {object} response.Body "账号或密码错误"
// @Failure 429 {object} response.Body "登录失败次数过多，IP 已被锁定"
// @Router /login [post]
func (h *Handler) Login(c *gin.Context) {
	ip := c.ClientIP()
	// IP 锁定门禁：连续失败达阈值的客户端 IP 直接 429（与 swagger 契约一致）
	if loginlock.LoginLock.IsLocked(ip) {
		// 锁定期内的每一次尝试都留痕：日志里能看出「爆破还在继续」，
		// 这是判断要不要进一步封禁、还是误锁了正常用户的主要依据
		logger.Warn(`登录被拒：客户端 IP 处于锁定期`,
			zap.String(`client_ip`, ip),
			zap.Duration(`lock_remaining`, loginlock.LoginLock.State(ip).Remaining()),
			zap.String(`request_id`, requestid.FromContext(c)))
		response.Error(c, http.StatusTooManyRequests, "登录失败次数过多，IP 已被锁定，请稍后再试")
		return
	}
	var req authdata.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if req.CaptchaID != `` && !h.captcha.Verify(req.CaptchaID, req.Code) {
		logger.Warn(`登录失败：验证码错误`,
			zap.String(`username`, req.User),
			zap.String(`client_ip`, ip),
			zap.String(`request_id`, requestid.FromContext(c)))
		response.BadRequest(c, "验证码错误")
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
		if state.Locked() {
			response.Error(c, http.StatusTooManyRequests, "登录失败次数过多，IP 已被锁定，请稍后再试")
			return
		}
		response.Error(c, http.StatusUnauthorized, msg)
		return
	}
	// 登录成功：清零该 IP 的失败计数
	loginlock.LoginLock.Reset(ip)
	// 成功事件同样留痕：排障时「某个账号在什么时候从哪个 IP 登录过」，
	// 与失败记录同等重要（异常时间/异常来源的登录是入侵排查的起点）。
	logger.Info(`登录成功`,
		zap.String(`username`, u.Username),
		zap.String(`client_ip`, ip),
		zap.String(`request_id`, requestid.FromContext(c)))
	h.session.SetUser(c.Request, u.Username, u)
	token := h.tokens.Issue(u.Username)
	if token == `` {
		response.ServerError(c, "登录令牌生成失败")
		return
	}
	// 登录成功回写安全入口 Cookie（1Panel 同款），后续请求可免头校验
	if safeentry.SafeEntry.Enabled() {
		if entry := safeentry.SafeEntry.Path(); entry != `` {
			setEntranceCookie(c, entry)
		}
	}
	response.OK(c, authdata.LoginResponse{
		Token:    token,
		Username: u.Username,
		Name:     u.Username,
	})
}

// Logout 登出：吊销令牌并销毁会话。
//
// @Summary 登出
// @Description 吊销当前令牌并销毁会话，前端清除本地 token 后跳转登录页
// @Tags auth
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /logout [post]
func (h *Handler) Logout(c *gin.Context) {
	uid := ``
	if token := bearerToken(c); token != `` {
		uid = h.tokens.Resolve(token)
		h.tokens.Revoke(token)
	}
	if uid == `` {
		// 仅持 Cookie 会话的客户端不带 Bearer：此时从登录态上下文取用户
		if v, ok := c.Get(middleware.CtxUserID); ok {
			uid, _ = v.(string)
		}
	}
	h.session.DestroyUser(c.Request)
	// 显式过期会话 Cookie（scs Destroy 已会在响应时删除，此处双保险），
	// 避免个别浏览器/代理场景下 Cookie 残留导致刷新后 AuthRequired 仍放行
	c.SetCookie(`gopanel_session`, ``, -1, `/`, ``, h.cfg.Server.CookieSecure, true)
	logger.Info(`用户登出`,
		zap.String(`username`, uid),
		zap.String(`client_ip`, c.ClientIP()),
		zap.String(`request_id`, requestid.FromContext(c)))
	response.OK(c, nil)
}
