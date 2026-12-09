package container

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	containerrepo "cnb.cool/liumou178/GoPanel/internal/repository/container"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	"cnb.cool/liumou178/GoPanel/internal/store"

	"github.com/gin-gonic/gin"
)

// handlerEgressInspect 返回与真实 Docker inspect 字段对齐的最小容器检查结果。
func handlerEgressInspect(networkMode string, running bool) map[string]any {
	return map[string]any{
		`Id`:   `c-egress`,
		`Name`: `/egress-demo`,
		`State`: map[string]any{
			`Running`: running,
		},
		`HostConfig`: map[string]any{
			`NetworkMode`: networkMode,
		},
		`NetworkSettings`: map[string]any{
			`Networks`: map[string]any{
				`bridge`: map[string]any{`NetworkID`: `n1`},
			},
		},
	}
}

// startEgressDockerStub 起一个 Unix socket 伪 Docker Engine，提供 inspect/network 两个端点。
func startEgressDockerStub(t *testing.T, inspect map[string]any) {
	t.Helper()
	dir := t.TempDir()
	sock := filepath.Join(dir, `docker.sock`)
	lis, err := net.Listen(`unix`, sock)
	if err != nil {
		t.Fatalf(`监听伪 Docker socket 失败: %v`, err)
	}
	writeJSON := func(w http.ResponseWriter, v any) {
		w.Header().Set(`Content-Type`, `application/json`)
		_ = json.NewEncoder(w).Encode(v)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if idx := strings.Index(path[1:], `/`); strings.HasPrefix(path, `/v`) && idx >= 0 {
			path = path[idx+1:]
		}
		switch {
		case strings.Compare(path, `/_ping`) == 0:
			w.Header().Set(`API-Version`, `1.57`)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`OK`))
		case strings.Compare(r.Method, http.MethodGet) == 0 && strings.HasPrefix(path, `/containers/`) && strings.HasSuffix(path, `/json`):
			writeJSON(w, inspect)
		case strings.Compare(r.Method, http.MethodGet) == 0 && strings.Compare(path, `/networks/n1`) == 0:
			writeJSON(w, map[string]any{`Name`: `bridge`, `Driver`: `bridge`})
		default:
			http.NotFound(w, r)
		}
	}))
	srv.Listener = lis
	srv.Start()
	t.Cleanup(srv.Close)
	t.Setenv(`DOCKER_HOST`, `unix://`+sock)
}

// handlerEgressDB 为 handler 集成测试准备独立策略库。
func handlerEgressDB(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: `sqlite`, Database: filepath.Join(t.TempDir(), `egress-handler.db`)})
	if err != nil {
		t.Fatalf(`打开数据库失败: %v`, err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
		store.SetDefault(nil)
	})
	store.SetDefault(db)
	if err := store.Migrate(db); err != nil {
		t.Fatalf(`迁移数据库失败: %v`, err)
	}
}

// installHandlerFakeFirewall 用空链桩替换 iptables/ip6tables，避免测试触碰宿主机规则。
func installHandlerFakeFirewall(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\nexit 0\n"
	for _, name := range []string{`iptables`, `ip6tables`} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			t.Fatalf(`写入假 %s 失败: %v`, name, err)
		}
	}
	t.Setenv(`PATH`, dir+string(os.PathListSeparator)+os.Getenv(`PATH`))
}

func newEgressHandlerRouter(svc *containersvc.Service) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	New(svc).Register(r.Group(`/api/manager/container`))
	return r
}

func postEgress(t *testing.T, r *gin.Engine, body string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, `/api/manager/container/container_egress`, strings.NewReader(body))
	req.Header.Set(`Content-Type`, `application/json`)
	r.ServeHTTP(w, req)
	return w
}

// TestContainerEgressHandlerLifecycle 接口成功开启/关闭，并真实落库与回显状态。
func TestContainerEgressHandlerLifecycle(t *testing.T) {
	startEgressDockerStub(t, handlerEgressInspect(`bridge`, false))
	handlerEgressDB(t)
	installHandlerFakeFirewall(t)
	r := newEgressHandlerRouter(&containersvc.Service{})

	w := postEgress(t, r, `{"id":"c-egress","enabled":true}`)
	if w.Code != http.StatusOK {
		t.Fatalf(`开启接口应返回 200，实际 %d: %s`, w.Code, w.Body.String())
	}
	var envelope struct {
		Code int `json:"code"`
		Data *struct {
			Enabled bool   `json:"enabled"`
			Applied bool   `json:"applied"`
			Message string `json:"message"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil {
		t.Fatalf(`解析响应失败: %v`, err)
	}
	if envelope.Code != http.StatusOK || envelope.Data == nil || !envelope.Data.Enabled || envelope.Data.Applied {
		t.Fatalf(`开启响应异常: %s`, w.Body.String())
	}
	policy, err := containerrepo.NewEgressRepo().Find(`docker`, `egress-demo`)
	if err != nil || policy == nil || strings.Compare(policy.ContainerID, `c-egress`) != 0 {
		t.Fatalf(`开启后策略落库异常: policy=%+v err=%v`, policy, err)
	}

	w = postEgress(t, r, `{"id":"c-egress","enabled":false}`)
	if w.Code != http.StatusOK {
		t.Fatalf(`关闭接口应返回 200，实际 %d: %s`, w.Code, w.Body.String())
	}
	if policy, err := containerrepo.NewEgressRepo().Find(`docker`, `egress-demo`); err != nil || policy != nil {
		t.Fatalf(`关闭后策略应删除: policy=%+v err=%v`, policy, err)
	}
}

// TestContainerEgressHandlerBadRequest 参数解析失败与空白 ID 在 handler 层直接拦截。
func TestContainerEgressHandlerBadRequest(t *testing.T) {
	r := newTestRouter()
	cases := []struct {
		name string
		body string
		want string
	}{
		{`非法 JSON`, `{"id":`, `请求参数错误`},
		{`缺少 ID`, `{"enabled":true}`, `请求参数错误`},
		{`空白 ID`, `{"id":"   ","enabled":true}`, `id 不能为空`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := postEgress(t, r, tc.body)
			if w.Code != http.StatusBadRequest {
				t.Fatalf(`应返回 400，实际 %d: %s`, w.Code, w.Body.String())
			}
			if !strings.Contains(w.Body.String(), tc.want) {
				t.Fatalf(`错误文案应包含 %q: %s`, tc.want, w.Body.String())
			}
		})
	}
}

// TestContainerEgressHandlerUnsupported 不支持的 host 网络映射为 400，而不是 500。
func TestContainerEgressHandlerUnsupported(t *testing.T) {
	startEgressDockerStub(t, handlerEgressInspect(`host`, true))
	r := newEgressHandlerRouter(&containersvc.Service{})
	w := postEgress(t, r, `{"id":"c-host","enabled":true}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf(`host 网络应返回 400，实际 %d: %s`, w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `不支持`) {
		t.Fatalf(`错误文案应说明网络模式不支持: %s`, w.Body.String())
	}
}
