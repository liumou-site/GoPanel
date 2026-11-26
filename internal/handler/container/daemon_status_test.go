// daemon_status_test.go Docker 配置生效状态接口 handler 测试。
package container

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
)

// daemon_status 即使连不上 Docker 引擎也应返回 200 与占位结果：
// 配置页要能打开，状态位显示「未知」而不是整页报错。
func TestDaemonStatusGetAlwaysOK(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	New(containersvc.Svc).Register(r.Group(`/api/manager/container`))

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, `/api/manager/container/daemon_status`, nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("应返回 200，实际 %d（%s）", w.Code, w.Body.String())
	}
}
