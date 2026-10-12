// auth_cookie.go：登录会话 Cookie / 令牌提取工具函数。
// 从 auth.go 拆出以满足 checkline 单文件行数上限。
package auth

import (
	"encoding/base64"
	"strings"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/auth"
	"github.com/gin-gonic/gin"
)

// setEntranceCookie 回写安全入口 Cookie（base64 编码 + HttpOnly，1Panel 同款）。
// 登录成功后写入，后续请求可凭 Cookie 通过中间件校验，无需重复携带请求头。
func setEntranceCookie(c *gin.Context, entrance string) {
	if entrance == `` {
		return
	}
	c.SetCookie(auth.EntranceCookieName, base64.StdEncoding.EncodeToString([]byte(entrance)), 0, `/`, ``, false, true)
}

// bearerToken 从 Authorization 头提取 Bearer 令牌。
func bearerToken(c *gin.Context) string {
	h := c.GetHeader(`Authorization`)
	if len(h) > 7 && strings.EqualFold(h[:7], `Bearer `) {
		return strings.TrimSpace(h[7:])
	}
	return ``
}
