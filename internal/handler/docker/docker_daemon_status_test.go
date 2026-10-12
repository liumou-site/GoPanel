// daemon_status_test.go Docker 配置生效状态接口 handler 测试。
package docker

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	dockersvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/docker"
)

// daemon_status 即使连不上 Docker 引擎也应返回 200 与占位结果：
// 配置页要能打开，状态位显示「未知」而不是整页报错。
func TestDaemonStatusGetAlwaysOK(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	New(dockersvc.Svc).Register(r.Group(`/api/manager/docker`))

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, `/api/manager/docker/daemon_status`, nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("应返回 200，实际 %d（%s）", w.Code, w.Body.String())
	}
}
