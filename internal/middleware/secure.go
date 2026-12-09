// secure.go 安全响应头 gin 中间件。
//
// 管理后台为内嵌 SPA（根 frontend.go），不加载第三方资源，
// 因此可安全启用以下响应头：
//   - X-Content-Type-Options: nosniff      防 MIME 嗅探
//   - X-Frame-Options: DENY                防点击劫持（iframe 嵌套）
//   - Content-Security-Policy: frame-ancestors 'none'  现代浏览器同效防护
//   - Content-Security-Policy: script-src 'self'       只允许加载本站脚本，
//     把「注入脚本 / 恶意第三方脚本」这条 XSS 路径直接堵死（令牌存在
//     localStorage，脚本执行面必须收缩）；SPA 产物全部是外部 module script，
//     没有内联脚本，因此不需要 'unsafe-inline'
//   - Referrer-Policy: strict-origin-when-cross-origin  减少 referer 泄漏
//   - Strict-Transport-Security: max-age=31536000       仅 HTTPS 请求时下发，
//     强制后续访问走 HTTPS（反向代理终止 TLS 时按 X-Forwarded-Proto 判定）
//
// 不设置 script-src / style-src 等限制性 CSP 指令：SPA 构建产物可能含
// 内联脚本 / 样式，过度限制会破坏页面；frame-ancestors 已覆盖主要框架风险。
package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// SecureHeaders 返回安全响应头中间件。
func SecureHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set(`X-Content-Type-Options`, `nosniff`)
		h.Set(`X-Frame-Options`, `DENY`)
		h.Set(`Content-Security-Policy`, `frame-ancestors 'none'; object-src 'none'; base-uri 'self'; script-src 'self'`)
		h.Set(`Referrer-Policy`, `strict-origin-when-cross-origin`)
		if isHTTPS(c.Request) {
			h.Set(`Strict-Transport-Security`, `max-age=31536000`)
		}
		c.Next()
	}
}

// isHTTPS 判定请求是否经 TLS（直连 TLS 或反向代理转发）。
func isHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get(`X-Forwarded-Proto`)), `https`)
}
