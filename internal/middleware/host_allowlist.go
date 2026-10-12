// host_allowlist.go 访问 URL 白名单 gin 中间件。
//
// 开启白名单后，仅白名单 Host（域名/主机名/IP）与回环地址可访问面板，
// 其余来源（服务器公网 IP / 局域网 IP 直接访问等）返回 403。
// 回环地址（127.0.0.0/8、::1、localhost）恒放行：启用后即使域名配置
// 有误，管理员仍可经本机回环访问后台修正配置，不会把自己锁在系统外。
package middleware

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/hostallowlist"
)

// HostAllowlist 返回访问 URL 白名单中间件。
func HostAllowlist() gin.HandlerFunc {
	return func(c *gin.Context) {
		if hostallowlist.Svc.IsExemptPath(c.Request.URL.Path) {
			c.Next()
			return
		}
		if hostallowlist.Svc.Allowed(c.Request.Host) {
			c.Next()
			return
		}
		response.Error(c, 403, "当前访问 URL 不在白名单中")
		c.Abort()
	}
}
