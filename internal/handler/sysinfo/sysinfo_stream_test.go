// sysinfo_stream_test.go 实时指标流路由注册回归测试。
//
// 教训同 ssh 终端：handler 实现了但漏挂路由，前端签票据会 404。
// 本用例保证票据签发与 WS 升级两条路由随 handler 注册生效。
package sysinfo

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	"cnb.cool/liumou178/GoPanel/internal/service/sysinfo"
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
	if body.Code != 200 || strings.Compare(body.Data.Ticket, ``) == 0 {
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

// TestPanelStreamRouteRegisteredAndPushes 主程序运行信息流：路由注册
// （免登录组）+ 凭合法票据升级后首帧即收到 panel 事件（含运行时长与版本）。
func TestPanelStreamRouteRegisteredAndPushes(t *testing.T) {
	engine := newStreamTestEngine()

	// 无票据：应到 handler（403）而非 404
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, `/api/system/panel_stream`, nil))
	if rec.Code == http.StatusNotFound {
		t.Fatal(`GET /api/system/panel_stream 未注册（404）`)
	}
	if rec.Code != http.StatusForbidden {
		t.Fatalf(`无票据应返回 403，实际 %d`, rec.Code)
	}

	// 合法票据：升级后首帧为 panel 事件（升级端点用真实 WS 握手）
	ticket, _, err := sysinfo.IssueMetricsTicket()
	if err != nil {
		t.Fatalf(`签发票据失败: %v`, err)
	}
	srv := httptest.NewServer(engine)
	defer srv.Close()
	url := `ws` + strings.TrimPrefix(srv.URL, `http`) +
		`/api/system/panel_stream?ticket=` + url.QueryEscape(ticket)
	wsConn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf(`凭票据升级失败: %v`, err)
	}
	defer func() { _ = wsConn.Close() }()
	_, msg, err := wsConn.ReadMessage()
	if err != nil {
		t.Fatalf(`读取首帧失败: %v`, err)
	}
	var frame struct {
		Event string `json:"event"`
		Data  *struct {
			Version    string  `json:"version"`
			UptimeSec  int64   `json:"uptime_sec"`
			PID        int     `json:"pid"`
			CPUPercent float64 `json:"cpu_percent"`
		} `json:"data"`
	}
	if err := json.Unmarshal(msg, &frame); err != nil {
		t.Fatalf(`首帧解析失败: %v（%s）`, err, msg)
	}
	if strings.Compare(frame.Event, `panel`) != 0 || frame.Data == nil {
		t.Fatalf(`首帧应为 panel 事件，实际 %s（%s）`, frame.Event, msg)
	}
	if strings.Compare(frame.Data.Version, ``) == 0 || frame.Data.PID <= 0 || frame.Data.UptimeSec < 0 {
		t.Fatalf(`运行信息字段异常: %s`, msg)
	}
}
