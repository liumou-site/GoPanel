// trusted_proxies_test.go 信任代理配置测试：
// 默认不信任任何代理头时，伪造 X-Forwarded-For 不得影响 ClientIP——
// 这是 IP 白名单与登录失败锁定的正确性前提。
package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func newClientIPRouter(t *testing.T, trusted []string) (*gin.Engine, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	e := gin.New()
	if err := e.SetTrustedProxies(trusted); err != nil {
		t.Fatalf("SetTrustedProxies 失败: %v", err)
	}
	e.GET(`/`, func(c *gin.Context) {
		c.String(http.StatusOK, c.ClientIP())
	})
	w := httptest.NewRecorder()
	return e, w
}

func TestClientIPFallsBackToRemoteAddr(t *testing.T) {
	// 默认（SetTrustedProxies(nil)）：伪造 XFF / X-Real-IP 均不生效
	e, w := newClientIPRouter(t, nil)
	req := httptest.NewRequest(http.MethodGet, `http://panel.example.com/`, nil)
	req.Header.Set(`X-Forwarded-For`, `6.6.6.6`)
	req.Header.Set(`X-Real-IP`, `7.7.7.7`)
	req.RemoteAddr = `203.0.113.10:52341`
	e.ServeHTTP(w, req)
	if strings.Compare(w.Body.String(), `203.0.113.10`) != 0 {
		t.Fatalf("ClientIP 应取对端地址, got %q", w.Body.String())
	}
}

func TestClientIPTrustsConfiguredProxy(t *testing.T) {
	// 显式信任回环代理时，来自可信代理的 XFF 被采信（反向代理部署场景）
	e, w := newClientIPRouter(t, []string{`127.0.0.1/32`, `::1`})
	req := httptest.NewRequest(http.MethodGet, `http://panel.example.com/`, nil)
	req.Header.Set(`X-Forwarded-For`, `198.51.100.7`)
	req.RemoteAddr = `127.0.0.1:52341`
	e.ServeHTTP(w, req)
	if strings.Compare(w.Body.String(), `198.51.100.7`) != 0 {
		t.Fatalf("可信代理的 XFF 应被采信, got %q", w.Body.String())
	}

	// 不可信来源直连时 XFF 仍不生效
	e2, w2 := newClientIPRouter(t, []string{`127.0.0.1/32`})
	req2 := httptest.NewRequest(http.MethodGet, `http://panel.example.com/`, nil)
	req2.Header.Set(`X-Forwarded-For`, `6.6.6.6`)
	req2.RemoteAddr = `203.0.113.10:52341`
	e2.ServeHTTP(w2, req2)
	if strings.Compare(w2.Body.String(), `203.0.113.10`) != 0 {
		t.Fatalf("不可信来源的 XFF 不应生效, got %q", w2.Body.String())
	}
}
