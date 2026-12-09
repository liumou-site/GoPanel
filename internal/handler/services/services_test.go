package services

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/moby/moby/api/types/container"

	"cnb.cool/liumou178/GoPanel/internal/service/servicemgr"
)

// services_test.go 服务管理路由测试（容器列表注入为空，走原生探测）。
// 状态查询路径上若本机装有任何清单服务，会执行只读的 systemctl 查询命令。

func newTestRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	// 临时注入空容器列表并恢复默认，避免测试环境触碰 Docker API
	servicemgr.Svc.SetListFn(func() []container.Summary { return nil })
	t.Cleanup(func() { servicemgr.Svc.SetListFn(nil) })
	New().Register(r.Group(`/api/manager/services`))
	return r
}

func doGet(r *gin.Engine, path string) (int, map[string]any) {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	r.ServeHTTP(w, req)
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	return w.Code, body
}

func TestIndexReturnsSnapshot(t *testing.T) {
	r := newTestRouter(t)
	code, body := doGet(r, `/api/manager/services`)
	if code != http.StatusOK {
		t.Fatalf("总览应返回 200: %d %v", code, body)
	}
	data, _ := body[`data`].(map[string]any)
	if data[`environment`] == nil || data[`services`] == nil {
		t.Fatalf("快照应含 environment 与 services: %#v", body)
	}
}

func TestShowUnknownService(t *testing.T) {
	r := newTestRouter(t)
	code, body := doGet(r, `/api/manager/services/not-in-catalog`)
	if code != http.StatusNotFound {
		t.Fatalf("清单外服务应返回 404: %d %v", code, body)
	}
	if msg, _ := body[`message`].(string); strings.Compare(msg, `服务不在管理清单内`) != 0 {
		t.Fatalf("错误文案不符: %v", body[`message`])
	}
}

func TestConfigWhitelistRejections(t *testing.T) {
	r := newTestRouter(t)
	// 白名单外路径 → 400
	code, _ := doGet(r, `/api/manager/services/nginx/config?path=/etc/passwd`)
	if code != http.StatusBadRequest {
		t.Fatalf("白名单外路径应返回 400: %d", code)
	}
	// 清单外服务 → 404
	code, _ = doGet(r, `/api/manager/services/not-in-catalog/config?path=/x`)
	if code != http.StatusNotFound {
		t.Fatalf("清单外服务应返回 404: %d", code)
	}
}

func TestConfigMissingFileTreatedAsError(t *testing.T) {
	if strings.Compare(runtime.GOOS, "windows") == 0 {
		t.Skip("依赖 POSIX 绝对路径与符号链接语义（目标环境 Linux），Windows 下跳过")
	}
	r := newTestRouter(t)
	// 白名单内但文件不存在的原生路径 → 500（错误经 c.Error 进入日志链）
	path := `/usr/local/openresty/nginx/conf/nginx.conf`
	code, body := doGet(r, `/api/manager/services/openresty/config?path=`+path)
	if code != http.StatusInternalServerError {
		t.Fatalf("不可读文件应返回 500: %d %v", code, body)
	}
}

func TestActionRejectsInvalidAction(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	New().Register(r.Group(`/api/manager/services`))
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, `/api/manager/services/nginx/reboot`, strings.NewReader(`{}`))
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("非法操作应返回 400: %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), `参数不合法`) {
		t.Fatalf("应返回白名单提示: %s", w.Body.String())
	}
}

func TestActionRejectsUnknownService(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	New().Register(r.Group(`/api/manager/services`))
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, `/api/manager/services/not-in-catalog/start`, strings.NewReader(`{}`))
	r.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("清单外服务操作应返回 404: %d", w.Code)
	}
}
