package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestSecureHeadersCSP 安全响应头必须限制脚本来源（令牌存 localStorage，
// 脚本执行面不收缩的话一次 XSS 就能直接取走登录态）。
func TestSecureHeadersCSP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(SecureHeaders())
	e.GET(`/x`, func(c *gin.Context) { c.Status(http.StatusNoContent) })

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, `/x`, nil))

	csp := rec.Header().Get(`Content-Security-Policy`)
	if !strings.Contains(csp, `script-src 'self'`) {
		t.Fatalf(`CSP 应限制脚本来源为本站，实际 %q`, csp)
	}
	if strings.Contains(csp, `unsafe-inline`) || strings.Contains(csp, `unsafe-eval`) {
		t.Fatalf(`CSP 不应放行内联 / eval，实际 %q`, csp)
	}
	if !strings.Contains(csp, `frame-ancestors 'none'`) {
		t.Fatalf(`CSP 应保留防嵌套指令，实际 %q`, csp)
	}
	if got := rec.Header().Get(`X-Content-Type-Options`); got != `nosniff` {
		t.Fatalf(`X-Content-Type-Options 异常: %q`, got)
	}
}
