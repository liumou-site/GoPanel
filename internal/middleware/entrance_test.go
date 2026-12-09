package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// ticketAuthWS 只放行 WebSocket 升级请求，普通 HTTP 访问同一路径仍需入口。
func TestIsTicketAuthWS(t *testing.T) {
	cases := []struct {
		name    string
		path    string
		upgrade string
		want    bool
	}{
		{`容器日志流`, `/api/manager/container/log_stream`, `websocket`, true},
		{`容器终端`, `/api/manager/container/terminal`, `WebSocket`, true},
		{`节点反代日志流`, `/api/node/abc/manager/container/log_stream`, `websocket`, true},
		{`实时指标流`, `/api/system/metrics_stream`, `websocket`, true},
		{`SSH 终端`, `/api/ssh/terminal`, `websocket`, true},
		{`普通 GET 日志流`, `/api/manager/container/log_stream`, ``, false},
		{`非升级请求`, `/api/manager/container/log_stream`, `h2c`, false},
		{`非票据端点`, `/api/manager/container/containers`, `websocket`, false},
		{`后缀相似但非精确`, `/api/manager/container/log_stream_evil`, `websocket`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodGet, tc.path, nil)
			if strings.Compare(tc.upgrade, ``) != 0 {
				c.Request.Header.Set(`Upgrade`, tc.upgrade)
			}
			if got := isTicketAuthWS(c); got != tc.want {
				t.Fatalf(`isTicketAuthWS(%s, Upgrade=%q) = %v, 期望 %v`, tc.path, tc.upgrade, got, tc.want)
			}
		})
	}
}
