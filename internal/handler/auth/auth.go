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
	"fmt"
	"net/http"
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/auth"
	"cnb.cool/liumou178/GoPanel/internal/config"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/middleware"
	authdata "cnb.cool/liumou178/GoPanel/internal/model/auth"
	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liumou178/GoPanel/internal/requestid"
	authsvc "cnb.cool/liumou178/GoPanel/internal/service/auth"
	setupsvc "cnb.cool/liumou178/GoPanel/internal/service/setup"
	"cnb.cool/liuyi178/library/response"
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
	g.POST(`/login`, middleware.RateLimit(30, time.Minute), h.Login)
	g.POST(`/logout`, middleware.RateLimit(30, time.Minute), h.Logout)

	authg := g.Group(`/auth`)
	authg.GET(`/entry`, middleware.RateLimit(60, time.Minute), h.Entry)
	authg.GET(`/captcha`, middleware.RateLimit(60, time.Minute), h.Captcha)
	authg.GET(`/sm2-key`, middleware.RateLimit(60, time.Minute), h.SM2Key)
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
// @Success 200 {object} response.Response "操作成功"
// @Failure 500 {object} response.Response "验证码生成失败"
// @Router /auth/captcha [get]
func (h *Handler) Captcha(c *gin.Context) {
	// 验证码 ID 是一次性凭证：一旦被任何中间层（浏览器/反代/CDN）缓存复用，
	// 用户就会拿着已消费的 ID 反复提交，表现为「怎么输都验证码错误」。
	c.Header(`Cache-Control`, `no-store`)
	if h.captcha == nil {
		response.ErrorResponse(c, http.StatusServiceUnavailable, "验证码服务不可用")
		return
	}
	id, b64, err := h.captcha.Generate()
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "验证码生成失败", err)
		return
	}
	image := b64
	if !strings.HasPrefix(b64, `data:`) {
		image = `data:image/png;base64,` + b64
	}
	response.Success(c, "操作成功", authdata.CaptchaResponse{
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
// @Success 200 {object} response.Response "操作成功"
// @Router /auth/sm2-key [get]
func (h *Handler) SM2Key(c *gin.Context) {
	pub, err := auth.SM2PublicKeyHex()
	if err != nil {
		httperr.Failure(c, "加密服务不可用，请稍后重试", err)
		return
	}
	response.Success(c, "操作成功", authdata.SM2KeyResponse{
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
// @Success 200 {object} response.Response "操作成功"
// @Router /auth/oauth_providers [get]
func (h *Handler) OAuthProviders(c *gin.Context) {
	response.Success(c, "操作成功", []any{})
}

// Logout 登出：吊销令牌并销毁会话。
//
// @Summary 登出
// @Description 吊销当前令牌并销毁会话，前端清除本地 token 后跳转登录页
// @Tags auth
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /logout [post]
func (h *Handler) Logout(c *gin.Context) {
	uid := ``
	if token := bearerToken(c); strings.Compare(token, ``) != 0 {
		uid = h.tokens.Resolve(token)
		h.tokens.Revoke(token)
	}
	if strings.Compare(uid, ``) == 0 {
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
	recordLoginEvent(c, authdata.LoginEventParams{
		Category: ngingdata.OperationCategoryLogin,
		Action:   ngingdata.OperationActionLogout,
		Username: uid,
		Status:   200,
		Message:  `用户登出`,
	})
	response.Success(c, "操作成功", nil)
}
