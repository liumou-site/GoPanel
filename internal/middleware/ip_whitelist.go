// ip_whitelist.go IP 白名单 gin 中间件。
//
// 迁移自 backend/middleware/ip_whitelist.go：
// 非豁免路径上，白名单非空且来源 IP 不在其中时返回 403。
package middleware

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/ipwhitelist"
)

// IPWhitelist 返回 IP 白名单中间件。
func IPWhitelist() gin.HandlerFunc {
	return func(c *gin.Context) {
		if ipwhitelist.IsExemptPath(c.Request.URL.Path) {
			c.Next()
			return
		}
		if !ipwhitelist.IsLoaded() {
			ipwhitelist.Reload()
		}
		if ipwhitelist.IsAllowed(c.ClientIP()) {
			c.Next()
			return
		}
		response.Error(c, 403, "IP 不在白名单中")
		c.Abort()
	}
}
