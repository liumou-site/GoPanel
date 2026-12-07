package systemd

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/service/servicemgr"
)

func TestRegisterRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	h := New()
	h.Register(engine.Group(`/api/manager/systemd`))

	want := map[string]bool{
		http.MethodGet + ` /api/manager/systemd`:                true,
		http.MethodGet + ` /api/manager/systemd/:name`:          true,
		http.MethodPost + ` /api/manager/systemd/:name/:action`: true,
	}
	if len(engine.Routes()) != len(want) {
		t.Fatalf(`路由数量应为 %d，实际 %d`, len(want), len(engine.Routes()))
	}
	for _, route := range engine.Routes() {
		key := route.Method + ` ` + route.Path
		if !want[key] {
			t.Fatalf(`出现未预期路由: %s`, key)
		}
		delete(want, key)
	}
	if len(want) != 0 {
		t.Fatalf(`缺少路由: %#v`, want)
	}
}

func TestWriteErrorMapping(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{name: `参数非法`, err: servicemgr.ErrInvalidInput, wantStatus: http.StatusBadRequest},
		{name: `unit 不存在`, err: servicemgr.ErrNotFound, wantStatus: http.StatusNotFound},
		{name: `systemd 不可用`, err: servicemgr.ErrNotAvailable, wantStatus: http.StatusConflict},
		{name: `执行失败`, err: errors.New(`systemctl restart 失败`), wantStatus: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			writeError(ctx, tt.err)
			if recorder.Code != tt.wantStatus {
				t.Fatalf(`状态码应为 %d，实际 %d，响应 %s`, tt.wantStatus, recorder.Code, recorder.Body.String())
			}
		})
	}
}
