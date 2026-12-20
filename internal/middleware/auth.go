// 认证与会话相关的 gin 中间件。
package middleware

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/auth"
	"cnb.cool/liumou178/GoPanel/internal/internalinvoke"
	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	"cnb.cool/liumou178/GoPanel/internal/service/apikey"
	"cnb.cool/liuyi178/library/response"
)

// ContextKey 请求上下文键。
const (
	// CtxUserID 当前登录用户标识。历史命名沿用「ID」，但登录链路
	// （TokenManager.Issue / SessionManager.SetUser / apikey.CreatedBy）
	// 写入的是唯一用户名，RBAC 与各 handler 均按此口径消费。
	CtxUserID   = "ctx_user_id"
	CtxUser     = "ctx_user"
	CtxAPIKeyID = "ctx_api_key_id" // #nosec G101 -- gin 上下文键名，不是凭据
)

// Session 把 scs 会话管理器接入 gin（LoadAndSave 包装）。
//
// 非 /api 路径（SPA 静态产物与前端路由）不使用登录态：跳过会话装载，
// 首屏数十个产物请求因此不再产生 scs 的锁与内存分配开销。
func Session(sm *auth.SessionManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !isAPIPath(c.Request.URL.Path) {
			c.Next()
			return
		}
		next := sm.LoadAndSave(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c.Request = r
			c.Next()
		}))
		next.ServeHTTP(c.Writer, c.Request)
	}
}

// isAPIPath 判断请求是否属于登录态接口域（/api 与 /api/...）。
func isAPIPath(path string) bool {
	return path == `/api` || strings.HasPrefix(path, `/api/`)
}

// AuthRequired 登录校验：未登录返回 401。
// 依次尝试 Bearer 令牌（新前端 client.ts 传递）、scs cookie 会话与
// X-API-Key（系统设置开启后生效，且来源 IP 必须命中该 Key 的白名单）；
// 任一命中即写入登录用户 ID 到上下文（CtxUserID）。
func AuthRequired(sm *auth.SessionManager, tm *auth.TokenManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 进程内自调用（AI 数据工具 / MCP）：随机令牌校验通过即以指定用户身份放行，
		// 令牌只在面板进程内存中存在，外部请求无法伪造（见 internalinvoke 包注释）。
		if uid := internalinvoke.UID(c.Request); strings.Compare(uid, "") != 0 {
			if !auth.VerifyUserState(uid, 0) {
				response.ErrorResponse(c, http.StatusUnauthorized, "账号已禁用或登录已失效")
				c.Abort()
				return
			}
			c.Set(CtxUserID, uid)
			if keyID := internalinvoke.APIKeyID(c.Request); strings.Compare(keyID, "") != 0 {
				c.Set(CtxAPIKeyID, keyID)
			}
			c.Next()
			return
		}
		uid := ""
		var authVersion uint
		versionBound := false
		if token := bearerToken(c); strings.Compare(token, "") != 0 {
			uid, authVersion = tm.ResolveWithVersion(token)
			versionBound = strings.Compare(uid, "") != 0
			// Authorization: Bearer 同时兼容 API Key（MCP / 外部工具常只支持
			// 这一种头写法）。先按登录令牌解析，失败再按 API Key 校验；两者
			// 使用不同前缀，不会把合法 JWT 误判成 Key。
			if strings.Compare(uid, "") == 0 {
				if identity, ok := apikey.VerifyIdentity(token, c.ClientIP()); ok {
					uid = identity.User
					versionBound = false
					c.Set(CtxAPIKeyID, identity.KeyID)
				}
			}
		}
		if strings.Compare(uid, "") == 0 {
			uid = sm.GetUserID(c.Request)
			if strings.Compare(uid, "") != 0 {
				authVersion = sm.GetAuthVersion(c.Request)
				versionBound = true
			}
		}
		if strings.Compare(uid, "") == 0 {
			if key := strings.TrimSpace(c.GetHeader(apikey.HeaderName)); strings.Compare(key, "") != 0 {
				identity, ok := apikey.VerifyIdentity(key, c.ClientIP())
				uid = identity.User
				versionBound = false
				if !ok {
					// 带上具体卡在哪一步：功能未启用 / 密钥不存在或已禁用 /
					// 来源 IP 不在白名单，三者的修复动作完全不同，只回一句
					// 「API Key 无效」等于让人逐个试。不回显 Key 内容。
					reason := apikey.FailReason(key, c.ClientIP())
					_ = c.Error(errors.New(reason))
					response.ErrorResponse(c, http.StatusUnauthorized, "API Key 无效、未启用或来源 IP 不在白名单")
					RecordBlock(c, ngingdata.OperationActionBlockAuth, reason, http.StatusUnauthorized)
					c.Abort()
					return
				}
				c.Set(CtxAPIKeyID, identity.KeyID)
			}
		}
		if strings.Compare(uid, "") == 0 {
			// 401 归因进 gin 错误链（响应日志的 detail 字段带出）：浏览器 WS
			// 握手无法携带 Authorization 头、只剩会话 Cookie 一条通道，「没带
			// Cookie」与「带了但会话已失效」的修复动作完全不同——前者查浏览器
			// 为何拒收 Cookie（Secure 标志 / 隐私模式），后者查会话有效期。
			reason := authFailReason(sm, c)
			_ = c.Error(reason)
			response.ErrorResponse(c, http.StatusUnauthorized, "未登录或会话已过期")
			// 未登录被拦是入侵探测的主要信号（尤其无凭据反复请求），必须留痕
			RecordBlock(c, ngingdata.OperationActionBlockAuth, reason.Error(), http.StatusUnauthorized)
			c.Abort()
			return
		}
		if versionBound && !auth.VerifyUserState(uid, authVersion) {
			reason := "账号已禁用或认证已失效（密码已修改/会话已吊销）"
			_ = c.Error(errors.New(reason))
			response.ErrorResponse(c, http.StatusUnauthorized, "登录状态已失效，请重新登录")
			RecordBlock(c, ngingdata.OperationActionBlockAuth, reason, http.StatusUnauthorized)
			c.Abort()
			return
		}
		if !versionBound && !auth.VerifyUserState(uid, 0) {
			reason := "账号已禁用或不存在"
			_ = c.Error(errors.New(reason))
			response.ErrorResponse(c, http.StatusUnauthorized, "账号不可用")
			RecordBlock(c, ngingdata.OperationActionBlockAuth, reason, http.StatusUnauthorized)
			c.Abort()
			return
		}
		c.Set(CtxUserID, uid)
		c.Next()
	}
}

// bearerToken 从 Authorization 头提取 Bearer 令牌；不存在或格式不对返回空串。
func bearerToken(c *gin.Context) string {
	h := c.GetHeader("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "Bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

// authFailReason 归因登录校验失败：三种情况在日志里必须能区分。
func authFailReason(sm *auth.SessionManager, c *gin.Context) error {
	if strings.Compare(bearerToken(c), "") != 0 {
		return errors.New("bearer 令牌无效或已过期")
	}
	if _, err := c.Request.Cookie(sm.Cookie.Name); err == nil {
		return errors.New("会话 Cookie 已失效（过期或服务端会话不存在）")
	}
	return errors.New("请求未携带任何登录凭据（Authorization / 会话 Cookie）")
}
