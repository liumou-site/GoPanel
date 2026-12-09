package aiassistant

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	aiassetsvc "cnb.cool/liumou178/GoPanel/internal/service/aiasset"
	aiassistantsvc "cnb.cool/liumou178/GoPanel/internal/service/aiassistant"
)

func aiContext(t *testing.T) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/x", nil)
	return c, w
}

func TestWriteError(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		status int
	}{
		{"nil 不写响应", nil, http.StatusOK},
		{"NotFound", aiassistantsvc.ErrNotFound, http.StatusNotFound},
		{"InvalidInput", aiassistantsvc.ErrInvalidInput, http.StatusBadRequest},
		{"KeyMissing", aiassistantsvc.ErrKeyMissing, http.StatusBadRequest},
		{"NoActive", aiassistantsvc.ErrNoActive, http.StatusBadRequest},
		{"AIAsset NotVerified", aiassetsvc.ErrNotVerified, http.StatusBadRequest},
		{"AIAsset InUse", aiassetsvc.ErrInUse, http.StatusBadRequest},
		{"未知错误", errors.New("boom"), http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, w := aiContext(t)
			writeError(c, tc.err)
			if w.Code != tc.status {
				t.Fatalf("status = %d，期望 %d", w.Code, tc.status)
			}
			if tc.err != nil && len(c.Errors) == 0 {
				t.Fatal("错误应挂进 gin 错误链，供日志带出根因")
			}
		})
	}
}

func TestBindJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/x", strings.NewReader(`{"message":"hi"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	var body struct {
		Message string `json:"message"`
	}
	if !bindJSON(c, &body) || strings.Compare(body.Message, "hi") != 0 {
		t.Fatalf("合法 JSON 应绑定成功，实际 %+v", body)
	}

	w2 := httptest.NewRecorder()
	c2, _ := gin.CreateTestContext(w2)
	c2.Request = httptest.NewRequest("POST", "/x", strings.NewReader(`{bad`))
	c2.Request.Header.Set("Content-Type", "application/json")
	if bindJSON(c2, &body) {
		t.Fatal("非法 JSON 应返回 false")
	}
	if w2.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应写 400，实际 %d", w2.Code)
	}
}
