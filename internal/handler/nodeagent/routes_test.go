package nodeagent

import (
	"testing"

	"github.com/gin-gonic/gin"
)

// RegisterAgent 与 RegisterSelf 是两套独立暴露面：agent 协议端点 vs 本机接入配置。
func TestRegisterAgentRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := New(nil)
	if h == nil {
		t.Fatal("New(nil) 应返回非 nil Handler")
	}
	r := gin.New()
	h.RegisterAgent(r.Group("/agent"))

	want := []string{
		"GET /agent/status", "GET /agent/hello", "GET /agent/metrics",
		"GET /agent/upgrade", "POST /agent/upgrade",
	}
	got := map[string]bool{}
	for _, route := range r.Routes() {
		got[route.Method+" "+route.Path] = true
	}
	for _, k := range want {
		if !got[k] {
			t.Errorf("agent 端缺少路由 %s", k)
		}
	}
}

func TestRegisterSelfRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := New(nil)
	r := gin.New()
	h.RegisterSelf(r.Group("/api"))

	want := []string{
		"GET /api/self", "PUT /api/self", "POST /api/self/refresh", "DELETE /api/self",
	}
	got := map[string]bool{}
	for _, route := range r.Routes() {
		got[route.Method+" "+route.Path] = true
	}
	for _, k := range want {
		if !got[k] {
			t.Errorf("本机接入配置缺少路由 %s", k)
		}
	}
}
