// ssh_terminal_test.go 终端路由注册回归测试。
//
// 线上教训：TerminalTicket handler 已实现但漏挂到 Register（登录组），
// 前端签发票据 404。本用例保证终端两条路由随 handler 注册生效。
package ssh

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func newTerminalTestEngine() *gin.Engine {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	h := New()
	h.Register(engine.Group(`/api/ssh`))
	h.RegisterPublic(engine.Group(`/api/ssh`))
	return engine
}

// TestTerminalRoutesRegistered 票据签发与 WS 升级路由存在（缺失时 gin 返回 404）。
func TestTerminalRoutesRegistered(t *testing.T) {
	engine := newTerminalTestEngine()

	// 1. 票据签发（需登录组）：root 环境返回 200 + 票据，非 root 返回 400，均不应 404
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, `/api/ssh/terminal_ticket`, nil))
	if rec.Code == http.StatusNotFound {
		t.Fatal(`POST /api/ssh/terminal_ticket 未注册（404）`)
	}
	if rec.Code == http.StatusOK {
		var body struct {
			Code int `json:"code"`
			Data struct {
				Ticket string `json:"ticket"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf(`票据响应解析失败: %v`, err)
		}
		if body.Code != 200 || strings.Compare(body.Data.Ticket, ``) == 0 {
			t.Fatalf(`票据响应异常: %s`, rec.Body.String())
		}
	}

	// 2. WS 升级路由（免登录组）：无票据请求应到达 handler（403 拒绝），不应 404
	rec2 := httptest.NewRecorder()
	engine.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, `/api/ssh/terminal`, nil))
	if rec2.Code == http.StatusNotFound {
		t.Fatal(`GET /api/ssh/terminal 未注册（404）`)
	}
}
