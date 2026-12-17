package container

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
)

func TestKiriModeRejectsBuilderRoutes(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, settingsdata.DefaultKiriEndpoint)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	New(nil).Register(r.Group(`/api/manager/container`))
	cases := []struct {
		method string
		path   string
	}{
		{http.MethodGet, `/api/manager/container/builders`},
		{http.MethodPost, `/api/manager/container/builder_create`},
		{http.MethodPost, `/api/manager/container/builder_use`},
		{http.MethodPost, `/api/manager/container/builder_bootstrap`},
		{http.MethodPost, `/api/manager/container/builder_stop`},
		{http.MethodPost, `/api/manager/container/builder_remove`},
		{http.MethodPost, `/api/manager/container/builder_prune`},
	}
	for _, tc := range cases {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{"name":"ci"}`))
		req.Header.Set(`Content-Type`, `application/json`)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s %s 应返回 400，实际 %d（%s）", tc.method, tc.path, w.Code, w.Body.String())
			continue
		}
		if !strings.Contains(w.Body.String(), `构建器管理仅支持 Docker 引擎`) ||
			!strings.Contains(w.Body.String(), `Kiri`) {
			t.Errorf("%s %s 应说明 Kiri 不支持，实际 %s", tc.method, tc.path, w.Body.String())
		}
	}
}

func TestBuilderHandlerPassesBackendError(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\necho \"ERROR: builder already exists\" >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(dir, `docker`), []byte(script), 0o755); err != nil {
		t.Fatalf("写入伪 docker 失败: %v", err)
	}
	t.Setenv(`PATH`, dir+string(os.PathListSeparator)+os.Getenv(`PATH`))
	t.Setenv(`DOCKER_HOST`, settingsdata.DefaultDockerEndpoint)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	New(nil).Register(r.Group(`/api/manager/container`))

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, `/api/manager/container/builder_create`,
		strings.NewReader(`{"name":"ci","driver":"docker-container"}`))
	req.Header.Set(`Content-Type`, `application/json`)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("创建失败应返回 400，实际 %d（%s）", w.Code, w.Body.String())
	}
	body := w.Body.String()
	if !strings.Contains(body, `docker buildx create 失败`) ||
		!strings.Contains(body, `ERROR: builder already exists`) {
		t.Fatalf("响应应透传后端实际错误，实际: %s", body)
	}
}

func TestRuntimeBuilderCapability(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	New(nil).Register(r.Group(`/api/manager/container`))
	request := func(host string) string {
		t.Setenv(`DOCKER_HOST`, host)
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, `/api/manager/container/runtime`, nil)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("runtime 应返回 200，实际 %d（%s）", w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	if body := request(settingsdata.DefaultDockerEndpoint); !strings.Contains(body, `"builder_management":true`) {
		t.Fatalf("Docker 引擎应开启 builder_management，实际: %s", body)
	}
	if body := request(settingsdata.DefaultKiriEndpoint); !strings.Contains(body, `"builder_management":false`) {
		t.Fatalf("Kiri 引擎应关闭 builder_management，实际: %s", body)
	}
}
