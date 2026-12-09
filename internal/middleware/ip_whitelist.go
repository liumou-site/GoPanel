// ip_whitelist.go IP 白名单 gin 中间件。
//
// 迁移自 backend/middleware/ip_whitelist.go：
// 非豁免路径上，白名单非空且来源 IP 不在其中时返回 403。
package middleware

import (
	"net/http"

	"fmt"

	"github.com/gin-gonic/gin"

	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	"cnb.cool/liumou178/GoPanel/internal/response"
	"cnb.cool/liumou178/GoPanel/internal/service/ipwhitelist"
)

// IPWhitelist 返回 IP 白名单中间件。
func IPWhitelist() gin.HandlerFunc {
	return func(c *gin.Context) {
		if ipwhitelist.IsExemptPath(c.Request.URL.Path) {
			c.Next()
			return
		}
		if !ipwhitelist.IsLoaded() {
			// 带退避的懒加载：数据库故障时不会每个请求都去查一次
			ipwhitelist.ReloadIfNeeded()
		}
		if ipwhitelist.IsAllowed(c.ClientIP()) {
			c.Next()
			return
		}
		// 拒绝原因里带出 IP 的推导链：面板大多跑在反代后面，client_ip 究竟取自
		// X-Forwarded-For、X-Real-IP 还是 RemoteAddr，直接决定「该把哪个地址加进
		// 白名单」。只回一句「IP 不在白名单中」，排障只能靠猜（这也是被白名单
		// 锁在门外时最常见的一类求助）。
		_ = c.Error(fmt.Errorf(
			`IP 不在白名单中：解析得到的 client_ip=%s（remote_addr=%s, x-forwarded-for=%q, x-real-ip=%q）`,
			c.ClientIP(), c.Request.RemoteAddr,
			c.GetHeader(`X-Forwarded-For`), c.GetHeader(`X-Real-IP`)))
		response.Error(c, 403, "IP 不在白名单中")
		RecordBlock(c, ngingdata.OperationActionBlockOther, `来源 IP 不在白名单：`+c.ClientIP(), http.StatusForbidden)
		c.Abort()
	}
}
