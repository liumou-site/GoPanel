// docker_daemon_logs_test.go Docker 服务日志接口 handler 测试。
package docker

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	dockersvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/docker"
)

// daemon_logs 即使读不到日志也应返回 200（内容为空 + 说明），
// 让「重启结果」这条链路不因日志缺失而整体报错。
func TestDaemonLogsGetAlwaysOK(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	New(dockersvc.Svc).Register(r.Group(`/api/manager/docker`))

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, `/api/manager/docker/daemon_logs`, nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("应返回 200，实际 %d（%s）", w.Code, w.Body.String())
	}
}
