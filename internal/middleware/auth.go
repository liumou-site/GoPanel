// 认证与会话相关的 gin 中间件。
package middleware

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/auth"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/apikey"
)

// ContextKey 请求上下文键。
const (
	CtxUserID = "ctx_user_id"
	CtxUser   = "ctx_user"
)

// Session 把 scs 会话管理器接入 gin（LoadAndSave 包装）。
func Session(sm *auth.SessionManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		next := sm.LoadAndSave(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c.Request = r
			c.Next()
		}))
		next.ServeHTTP(c.Writer, c.Request)
	}
}

// AuthRequired 登录校验：未登录返回 401。
// 依次尝试 Bearer 令牌（新前端 client.ts 传递）、scs cookie 会话与
// X-API-Key（系统设置开启后生效，且来源 IP 必须命中该 Key 的白名单）；
// 任一命中即写入登录用户 ID 到上下文（CtxUserID）。
func AuthRequired(sm *auth.SessionManager, tm *auth.TokenManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid := ""
		if token := bearerToken(c); token != "" {
			uid = tm.Resolve(token)
		}
		if uid == "" {
			uid = sm.GetUserID(c.Request)
		}
		if uid == "" {
			if key := strings.TrimSpace(c.GetHeader(apikey.HeaderName)); key != "" {
				var ok bool
				uid, ok = apikey.Verify(key, c.ClientIP())
				if !ok {
					// 带上具体卡在哪一步：功能未启用 / 密钥不存在或已禁用 /
					// 来源 IP 不在白名单，三者的修复动作完全不同，只回一句
					// 「API Key 无效」等于让人逐个试。不回显 Key 内容。
					_ = c.Error(errors.New(apikey.FailReason(key, c.ClientIP())))
					response.Error(c, http.StatusUnauthorized, "API Key 无效、未启用或来源 IP 不在白名单")
					c.Abort()
					return
				}
			}
		}
		if uid == "" {
			response.Error(c, http.StatusUnauthorized, "未登录或会话已过期")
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
