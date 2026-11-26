package container

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
)

// daemon_restart_test.go Docker 守护进程重启 handler 的确认校验
// （服务层校验与真实重启见 internal/service/container 的测试）。

// ---------- handler 层：确认校验不通过时必须拒绝 ----------

func newRestartRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	New(containersvc.Svc).Register(r.Group(`/api/manager/container`))
	return r
}

func postRestart(body string) *httptest.ResponseRecorder {
	r := newRestartRouter()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, `/api/manager/container/daemon_restart`, strings.NewReader(body))
	req.Header.Set(`Content-Type`, `application/json`)
	r.ServeHTTP(w, req)
	return w
}

func TestDaemonRestartHandlerRejectsWrongConfirm(t *testing.T) {
	for _, body := range []string{
		`{"confirm":""}`,
		`{"confirm":"确认"}`,
		`{"confirm":"确认重启 "}`,
		`{}`,
	} {
		w := postRestart(body)
		if w.Code != http.StatusBadRequest {
			t.Errorf("body=%s 应返回 400，实际 %d（%s）", body, w.Code, w.Body.String())
		}
	}
}

func TestDaemonRestartHandlerRejectsBadBody(t *testing.T) {
	w := postRestart(`not-json`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应返回 400，实际 %d", w.Code)
	}
}
