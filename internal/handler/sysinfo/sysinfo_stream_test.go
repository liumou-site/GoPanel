// sysinfo_stream_test.go 实时指标流路由注册回归测试。
//
// 教训同 ssh 终端：handler 实现了但漏挂路由，前端签票据会 404。
// 本用例保证票据签发与 WS 升级两条路由随 handler 注册生效。
package sysinfo

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/sysinfo"
)

// newStreamTestEngine 装配仅含系统信息域的测试引擎。
func newStreamTestEngine() *gin.Engine {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	h := New(sysinfo.SysInfoSvc)
	h.Register(engine.Group(`/api/system`))
	h.RegisterPublic(engine.Group(`/api/system`))
	return engine
}

// TestMetricsStreamRoutesRegistered 票据签发与 WS 升级路由存在（缺失时 gin 返回 404）。
func TestMetricsStreamRoutesRegistered(t *testing.T) {
	engine := newStreamTestEngine()

	// 1. 票据签发（登录组）：应返回 200 + 票据
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, `/api/system/metrics_ticket`, nil))
	if rec.Code == http.StatusNotFound {
		t.Fatal(`POST /api/system/metrics_ticket 未注册（404）`)
	}
	var body struct {
		Code int `json:"code"`
		Data struct {
			Ticket     string `json:"ticket"`
			IntervalMs int    `json:"interval_ms"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf(`票据响应解析失败: %v`, err)
	}
	if body.Code != 200 || body.Data.Ticket == `` {
		t.Fatalf(`票据响应异常: %s`, rec.Body.String())
	}
	if body.Data.IntervalMs <= 0 {
		t.Fatalf(`推送间隔应大于 0，实际 %d`, body.Data.IntervalMs)
	}

	// 2. WS 升级路由（免登录组）：无票据应到达 handler（403 拒绝），不应 404
	rec2 := httptest.NewRecorder()
	engine.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, `/api/system/metrics_stream`, nil))
	if rec2.Code == http.StatusNotFound {
		t.Fatal(`GET /api/system/metrics_stream 未注册（404）`)
	}
	if rec2.Code != http.StatusForbidden {
		t.Fatalf(`无票据应返回 403，实际 %d`, rec2.Code)
	}
}
