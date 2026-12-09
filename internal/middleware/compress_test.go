package middleware

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestCompressGzipJSON 客户端接受 gzip 时，JSON 响应应压缩且去掉原 Content-Length。
func TestCompressGzipJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(Compress())
	e.GET(`/json`, func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"data": strings.Repeat(`a`, 4096)})
	})

	req := httptest.NewRequest(http.MethodGet, `/json`, nil)
	req.Header.Set(`Accept-Encoding`, `gzip`)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if got := rec.Header().Get(`Content-Encoding`); got != `gzip` {
		t.Fatalf(`应返回 gzip 编码，实际 %q`, got)
	}
	if got := rec.Header().Get(`Content-Length`); got != `` {
		t.Fatalf(`压缩后不应带原 Content-Length，实际 %q`, got)
	}
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatalf(`响应不是合法 gzip: %v`, err)
	}
	raw, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf(`解压失败: %v`, err)
	}
	if !strings.Contains(string(raw), `aaaa`) {
		t.Fatalf(`解压内容异常: %s`, string(raw))
	}
}

// TestCompressSkips 不压缩的场景：未声明 gzip、SSE、WebSocket 升级、Range。
func TestCompressSkips(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(Compress())
	e.GET(`/plain`, func(c *gin.Context) {
		c.String(http.StatusOK, strings.Repeat(`a`, 4096))
	})

	cases := []struct {
		name    string
		headers map[string]string
	}{
		{name: `未声明 gzip`, headers: map[string]string{}},
		{name: `SSE`, headers: map[string]string{"Accept-Encoding": "gzip", "Accept": "text/event-stream"}},
		{name: `WebSocket 升级`, headers: map[string]string{"Accept-Encoding": "gzip", "Upgrade": "websocket", "Connection": "Upgrade"}},
		{name: `Range 续传`, headers: map[string]string{"Accept-Encoding": "gzip", "Range": "bytes=0-10"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, `/plain`, nil)
			for key, value := range tc.headers {
				req.Header.Set(key, value)
			}
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			if got := rec.Header().Get(`Content-Encoding`); got != `` {
				t.Fatalf(`不应压缩，实际 Content-Encoding=%q`, got)
			}
		})
	}
}
