package systemcheck

import (
	"testing"

	"github.com/gin-gonic/gin"
)

// Register 与 RegisterAgent 是两套不同暴露面：管理端多一个横向聚合 check/nodes，
// agent 端只挂两个只读本机端点（见 RegisterAgent 注释里的「最多两级节点」边界）。
func TestRegisterRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := New()
	if h == nil {
		t.Fatal("New() 应返回非 nil Handler")
	}
	r := gin.New()
	h.Register(r.Group("/api"))

	want := map[string]bool{
		"GET /api/check":       true,
		"POST /api/check":      true,
		"GET /api/check/nodes": true,
	}
	got := map[string]bool{}
	for _, route := range r.Routes() {
		got[route.Method+" "+route.Path] = true
	}
	for k := range want {
		if !got[k] {
			t.Errorf("管理端缺少路由 %s", k)
		}
	}

	withNodes := NewWithNodes(nil)
	if withNodes == nil {
		t.Fatal("NewWithNodes(nil) 应返回非 nil Handler")
	}
}

func TestRegisterAgentRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := New()
	r := gin.New()
	h.RegisterAgent(r.Group("/agent"))

	want := map[string]bool{
		"GET /agent/check":  true,
		"POST /agent/check": true,
	}
	got := map[string]bool{}
	for _, route := range r.Routes() {
		got[route.Method+" "+route.Path] = true
	}
	for k := range want {
		if !got[k] {
			t.Errorf("agent 端缺少路由 %s", k)
		}
	}
	// check/nodes 绝不能挂到 agent 端
	if got["GET /agent/check/nodes"] {
		t.Error("agent 端不应暴露横向聚合 check/nodes")
	}
}
