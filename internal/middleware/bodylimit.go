// bodylimit.go 请求体上限中间件。
//
// 为什么需要：net/http 只按时间（ReadTimeout / ReadHeaderTimeout）约束请求，
// 没有「最大字节数」概念；`c.ShouldBindJSON` 与 multipart 解析都会先读进内存 /
// 临时文件再判断内容，公网接口（统计上报）与文件上传因此可能被打满内存或磁盘。
// 这里按 Content-Type 分档限制，业务层的单文件上限仍然有效（这条只是兜底）。
package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	// DefaultJSONBodyLimit 普通 JSON / 表单请求体上限（8MB）。
	DefaultJSONBodyLimit int64 = 8 << 20
	// DefaultMultipartBodyLimit 文件 / 升级包上传请求体上限（4GB）。
	// 单文件的实际上限由业务层（如文件上传的 2GB）继续约束。
	DefaultMultipartBodyLimit int64 = 4 << 30
)

// BodyLimit 返回请求体上限中间件：multipart 走大档，其余走小档。
//
// 直接替换 Request.Body（http.MaxBytesReader）：读超限时返回错误，
// gin 的绑定与 multipart 解析会把它转成 400，不会把超大内容留在内存里。
func BodyLimit(jsonMax, multipartMax int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request == nil || c.Request.Body == nil || c.Request.Body == http.NoBody {
			c.Next()
			return
		}
		limit := jsonMax
		if isMultipart(c.ContentType()) {
			limit = multipartMax
		}
		if limit > 0 && c.Request.ContentLength != 0 {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		}
		c.Next()
	}
}

// isMultipart 判断请求是否为 multipart（上传）。
func isMultipart(contentType string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(contentType)), `multipart/form-data`)
}
