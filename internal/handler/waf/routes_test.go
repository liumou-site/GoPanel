package waf

import (
	"testing"

	"github.com/gin-gonic/gin"
)

// Register 只登记函数指针、不触碰注入的依赖，故可用 nil/零值构造后断言路由表。
// 这条契约防止「新增接口忘了注册」——路由漏了前端会直接 404。
func TestRegisterRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := New(nil)
	if h == nil {
		t.Fatal("New() 应返回非 nil Handler")
	}
	r := gin.New()
	g := r.Group("/api")
	h.Register(g)

	want := []struct {
		method string
		path   string
	}{
		{"GET", "/api/status"},
		{"GET", "/api/settings"},
		{"PUT", "/api/settings"},
		{"POST", "/api/apply"},
		{"POST", "/api/engine/install"},
		{"POST", "/api/crs/install"},
		{"GET", "/api/rules"},
		{"POST", "/api/rules"},
		{"PUT", "/api/rules/:id"},
		{"DELETE", "/api/rules/:id"},
		{"GET", "/api/sites"},
		{"PUT", "/api/sites/:uuid"},
		{"GET", "/api/logs"},
	}
	got := map[string]bool{}
	for _, route := range r.Routes() {
		got[route.Method+" "+route.Path] = true
	}
	for _, tc := range want {
		if !got[tc.method+" "+tc.path] {
			t.Errorf("缺少路由 %s %s", tc.method, tc.path)
		}
	}
}
