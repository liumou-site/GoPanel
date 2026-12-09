// auth_cookie.go：登录会话 Cookie / 令牌提取工具函数。
// 从 auth.go 拆出以满足 checkline 单文件行数上限。
package auth

import (
	"encoding/base64"
	"net/http"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/auth"
	"github.com/gin-gonic/gin"
)

// setEntranceCookie 回写安全入口 Cookie（base64 编码 + HttpOnly + Secure）。
// 登录成功后写入，后续请求可凭 Cookie 通过中间件校验，无需重复携带请求头。
// Secure 与会话 Cookie 共用配置，避免 HTTPS 部署下入口票据经明文通道回传。
func setEntranceCookie(c *gin.Context, entrance string, secure bool) {
	if strings.Compare(entrance, ``) == 0 {
		return
	}
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(auth.EntranceCookieName, base64.StdEncoding.EncodeToString([]byte(entrance)), 0, `/`, ``, secure, true)
}

// bearerToken 从 Authorization 头提取 Bearer 令牌。
func bearerToken(c *gin.Context) string {
	h := c.GetHeader(`Authorization`)
	if len(h) > 7 && strings.EqualFold(h[:7], `Bearer `) {
		return strings.TrimSpace(h[7:])
	}
	return ``
}
