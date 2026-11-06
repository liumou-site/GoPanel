package database

import (
	"testing"

	"github.com/gin-gonic/gin"

	dbservice "cnb.cool/liumou178/GoPanel/internal/service/database"
)

// TestDatabaseTerminalRoutesRegistered 终端增强端点与既有 :id 端点共存。
//
// gin 的路由树在同一层同时存在静态段与 :id 通配时可能因冲突 panic，
// 这里在装配阶段就把它拦住；同时确保主节点 Register 一次即可覆盖全部端点。
func TestDatabaseTerminalRoutesRegistered(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := New(&dbservice.Service{})
	group := r.Group(`/manager/database`)
	h.Register(group)
	h.RegisterTerminalWS(group)

	got := map[string]bool{}
	for _, route := range r.Routes() {
		got[route.Method+` `+route.Path] = true
	}
	want := []string{
		`GET /manager/database/:id/terminal/probe`,
		`POST /manager/database/:id/terminal_ticket`,
		`GET /manager/database/:id/terminal/databases`,
		`GET /manager/database/terminal/sessions`,
		`POST /manager/database/terminal/sessions/close_all`,
		`POST /manager/database/terminal/sessions/:sid/close`,
		`GET /manager/database/terminal/commands`,
		`POST /manager/database/terminal/commands`,
		`PUT /manager/database/terminal/commands/:uuid`,
		`DELETE /manager/database/terminal/commands/:uuid`,
		`GET /manager/database/terminal`,
	}
	for _, path := range want {
		if !got[path] {
			t.Errorf("缺少路由 %s", path)
		}
	}
}
