// metrics_stream_test.go 实时指标 WS 推流的集成验证（票据核销 + 首帧推送 + 间隔调整）。
package sysinfo

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// serveMetrics 起一个只挂指标流的测试服务。
func serveMetrics(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := SysInfoSvc.ServeMetricsStream(w, r); err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// TestIssueMetricsTicket 签发的票据形态正确且可被核销一次。
func TestIssueMetricsTicket(t *testing.T) {
	token, expires, err := IssueMetricsTicket()
	if err != nil {
		t.Fatalf(`签发票据失败: %v`, err)
	}
	if len(token) != metricsTicketBytes*2 {
		t.Fatalf(`票据长度异常: %d`, len(token))
	}
	if expires <= time.Now().Unix() {
		t.Fatalf(`票据过期时间异常: %d`, expires)
	}
	if err := consumeMetricsTicket(token); err != nil {
		t.Fatalf(`首次核销应成功: %v`, err)
	}
	// 一次性票据：二次核销必须失败
	if err := consumeMetricsTicket(token); err == nil {
		t.Fatal(`票据应仅可使用一次`)
	}
}

// TestConsumeMetricsTicketInvalid 空票据与非存在票据一律拒绝。
func TestConsumeMetricsTicketInvalid(t *testing.T) {
	if err := consumeMetricsTicket(``); err == nil {
		t.Fatal(`空票据应被拒绝`)
	}
	if err := consumeMetricsTicket(`deadbeef`); err == nil {
		t.Fatal(`未知票据应被拒绝`)
	}
}

// TestServeMetricsStreamNoTicket 无票据连接必须被拒（不得升级成功）。
func TestServeMetricsStreamNoTicket(t *testing.T) {
	srv := serveMetrics(t)
	url := `ws` + strings.TrimPrefix(srv.URL, `http`) + `/metrics_stream`
	ws, resp, err := websocket.DefaultDialer.Dial(url, nil)
	if err == nil {
		_ = ws.Close()
		t.Fatal(`无票据不应连接成功`)
	}
	if resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf(`应返回 403，实际: %v`, resp)
	}
}

// TestServeMetricsStreamPush 票据连接后应立即收到指标帧。
func TestServeMetricsStreamPush(t *testing.T) {
	token, _, err := IssueMetricsTicket()
	if err != nil {
		t.Fatalf(`签发票据失败: %v`, err)
	}
	srv := serveMetrics(t)
	url := `ws` + strings.TrimPrefix(srv.URL, `http`) + `/metrics_stream?ticket=` + token
	ws, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf(`WS 连接失败: %v`, err)
	}
	defer ws.Close()

	if err := ws.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var frame struct {
		Event string `json:"event"`
		Data  *struct {
			CollectedAt int64 `json:"collected_at"`
		} `json:"data"`
	}
	if err := ws.ReadJSON(&frame); err != nil {
		t.Fatalf(`读取首帧失败: %v`, err)
	}
	if strings.Compare(frame.Event, metricsEventData) != 0 {
		t.Fatalf(`首帧事件应为 %s，实际 %s`, metricsEventData, frame.Event)
	}
	if frame.Data == nil {
		t.Fatal(`首帧应携带指标数据`)
	}
	if frame.Data.CollectedAt <= 0 {
		t.Fatalf(`指标采集时间异常: %d`, frame.Data.CollectedAt)
	}
}

// TestPushInterval 客户端下发的间隔被收敛到合法区间。
func TestPushInterval(t *testing.T) {
	cases := []struct {
		in   int
		want time.Duration
	}{
		{0, DefaultPushInterval},
		{-1, DefaultPushInterval},
		{100, minPushInterval},
		{1000, time.Second},
		{999999, maxPushInterval},
	}
	for _, c := range cases {
		if got := pushInterval(metricsConfig{IntervalMs: c.in}); got != c.want {
			t.Fatalf(`pushInterval(%d) = %v, 期望 %v`, c.in, got, c.want)
		}
	}
}
