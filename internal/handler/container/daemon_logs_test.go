// daemon_logs_test.go Docker 服务日志接口 handler 测试。
package container

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
)

// daemon_logs 即使读不到日志也应返回 200（内容为空 + 说明），
// 让「重启结果」这条链路不因日志缺失而整体报错。
func TestDaemonLogsGetAlwaysOK(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	New(containersvc.Svc).Register(r.Group(`/api/manager/container`))

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, `/api/manager/container/daemon_logs`, nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("应返回 200，实际 %d（%s）", w.Code, w.Body.String())
	}
}
