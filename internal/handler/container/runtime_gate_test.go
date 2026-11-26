// runtime_gate_test.go Kiri 模式下 Docker 专属路由的服务端门禁测试。
package container

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
)

// TestKiriModeRejectsDockerOnlyRoutes 仅靠前端隐藏入口不够：
// 直接调用 daemon 配置 / 重启 / 系统镜像源接口也必须被拒绝，
// 避免误写 Docker daemon.json 或重启 docker.service。
func TestKiriModeRejectsDockerOnlyRoutes(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, settingsdata.DefaultKiriEndpoint)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	New(nil).Register(r.Group(`/api/manager/container`))

	cases := []struct {
		method string
		path   string
	}{
		{http.MethodGet, `/api/manager/container/daemon_config`},
		{http.MethodPut, `/api/manager/container/daemon_config`},
		{http.MethodGet, `/api/manager/container/daemon_status`},
		{http.MethodPost, `/api/manager/container/daemon_restart`},
		{http.MethodGet, `/api/manager/container/daemon_logs`},
		{http.MethodPost, `/api/manager/container/mirror_system`},
	}
	for _, tc := range cases {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{}`))
		req.Header.Set(`Content-Type`, `application/json`)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s %s 应返回 400，实际 %d（%s）", tc.method, tc.path, w.Code, w.Body.String())
			continue
		}
		if !strings.Contains(w.Body.String(), `Kiri`) {
			t.Errorf("%s %s 错误提示应说明 Kiri 模式，实际 %s", tc.method, tc.path, w.Body.String())
		}
	}
}

// TestKiriConfigRouteIsEngineScoped Kiri 配置只对 Kiri 引擎开放，
// Docker 模式下直接调接口也必须被拒绝（前端不应该显示该配置项）。
func TestKiriConfigRouteIsEngineScoped(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	New(nil).Register(r.Group(`/api/manager/container`))

	request := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, `/api/manager/container/kiri_config`, nil)
		r.ServeHTTP(w, req)
		return w
	}

	t.Setenv(`DOCKER_HOST`, settingsdata.DefaultDockerEndpoint)
	if w := request(); w.Code != http.StatusBadRequest {
		t.Errorf("Docker 模式应拒绝 Kiri 配置，实际 %d", w.Code)
	}
	t.Setenv(`DOCKER_HOST`, settingsdata.DefaultKiriEndpoint)
	if w := request(); w.Code != http.StatusOK {
		t.Errorf("Kiri 模式应返回 200，实际 %d（%s）", w.Code, w.Body.String())
	}
}
