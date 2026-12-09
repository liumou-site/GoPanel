// compress.go 响应压缩中间件（gzip）。
//
// 面板前端是内嵌 SPA，首屏要拉十数个带哈希的 JS/CSS 产物；面板自身不做压缩
// 时，远端运维（尤其经公网）会为此多传数百 KB 到数 MB。这里按内容类型压缩，
// 并跳过 WebSocket / SSE / Range / 已编码响应，避免破坏长连接与断点续传。
package middleware

import (
	"compress/gzip"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// compressMinBytes 小于该字节数的响应不压缩（gzip 头开销大于收益）。
const compressMinBytes = 1024

// Compress 返回 gzip 压缩中间件。
func Compress() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !acceptsGzip(c.Request) || skipCompress(c.Request) {
			c.Next()
			return
		}
		w := &gzipWriter{ResponseWriter: c.Writer}
		c.Writer = w
		c.Next()
		w.Close()
	}
}

// acceptsGzip 客户端是否接受 gzip。
func acceptsGzip(r *http.Request) bool {
	return strings.Contains(strings.ToLower(r.Header.Get(`Accept-Encoding`)), `gzip`)
}

// skipCompress 不压缩的请求：WebSocket 升级、SSE、Range（断点续传）。
func skipCompress(r *http.Request) bool {
	if strings.EqualFold(strings.TrimSpace(r.Header.Get(`Upgrade`)), `websocket`) {
		return true
	}
	if strings.Contains(strings.ToLower(r.Header.Get(`Accept`)), `text/event-stream`) {
		return true
	}
	return strings.TrimSpace(r.Header.Get(`Range`)) != ``
}

// gzipWriter 包装 gin.ResponseWriter，在首次写出时决定是否压缩。
type gzipWriter struct {
	gin.ResponseWriter // 内嵌原始 Writer（Hijack / Status / Size 等按原实现透传）
	gz                 *gzip.Writer
	decided            bool // 是否已做压缩判定
	compress           bool // 本次响应是否启用压缩
}

// WriteHeader 只记录状态码：压缩判定必须等到 Content-Type 已写入之后
// （gin 的 Render 会先 Status 再 WriteContentType，太早判定会读不到类型）。
func (w *gzipWriter) WriteHeader(code int) {
	w.ResponseWriter.WriteHeader(code)
}

// Write 写入响应体：压缩开启时经 gzip，否则原样透传。
func (w *gzipWriter) Write(data []byte) (int, error) {
	w.decide()
	if !w.compress {
		return w.ResponseWriter.Write(data)
	}
	return w.gz.Write(data)
}

// WriteString 与 Write 同语义（避免走 fmt 的 []byte 转换）。
func (w *gzipWriter) WriteString(s string) (int, error) {
	return w.Write([]byte(s))
}

// Flush 把缓冲区推到客户端（SSE / 流式响应走不到压缩分支，这里兼容两种状态）。
func (w *gzipWriter) Flush() {
	if w.compress && w.gz != nil {
		_ = w.gz.Flush()
	}
	w.ResponseWriter.Flush()
}

// Close 写出 gzip 尾并释放（幂等）。
func (w *gzipWriter) Close() {
	if w.gz != nil {
		_ = w.gz.Close()
		w.gz = nil
	}
}

// decide 首次写出前判定：内容类型可压缩、未编码、非空响应且体积值得压缩。
func (w *gzipWriter) decide() {
	if w.decided {
		return
	}
	w.decided = true
	// 响应头已发出（handler 显式 WriteHeaderNow / 已 flush）时不能再改编码，
	// 否则会出现「头里没有 gzip、身体却是 gzip」的坏响应。
	if w.Written() {
		return
	}
	header := w.Header()
	if strings.Compare(header.Get(`Content-Encoding`), ``) != 0 {
		return
	}
	status := w.Status()
	if status == http.StatusNoContent || status == http.StatusNotModified || status < http.StatusOK {
		return
	}
	if !compressible(header.Get(`Content-Type`)) {
		return
	}
	if n, err := strconv.ParseInt(header.Get(`Content-Length`), 10, 64); err == nil && n < compressMinBytes {
		return
	}
	// 压缩后长度未知：必须去掉原 Content-Length，交给分块传输
	header.Del(`Content-Length`)
	header.Set(`Content-Encoding`, `gzip`)
	header.Add(`Vary`, `Accept-Encoding`)
	w.gz = gzip.NewWriter(w.ResponseWriter)
	w.compress = true
}

// compressible 判断内容类型是否值得压缩（文本与 JSON 为主，图片 / 视频跳过）。
func compressible(contentType string) bool {
	ct := strings.ToLower(strings.TrimSpace(contentType))
	if strings.Compare(ct, ``) == 0 {
		return false
	}
	if i := strings.Index(ct, `;`); i >= 0 {
		ct = strings.TrimSpace(ct[:i])
	}
	switch {
	case strings.HasPrefix(ct, `text/`):
		return true
	case strings.HasPrefix(ct, `application/json`):
		return true
	case strings.HasPrefix(ct, `application/javascript`):
		return true
	case strings.HasPrefix(ct, `application/xml`):
		return true
	case strings.HasPrefix(ct, `application/x-javascript`):
		return true
	case strings.HasPrefix(ct, `image/svg+xml`):
		return true
	}
	return false
}
