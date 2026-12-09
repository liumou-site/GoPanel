package auth

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// 验证码依赖不可用时，密码登录必须 503 拒绝，不能省略验证码放行。
// API Key 不经过 /login，也不读取此抓取器，由认证中间件独立完成。
func TestLoginRejectsWhenCaptchaUnavailable(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &Handler{captcha: nil}
	body, _ := json.Marshal(map[string]string{`user`: `admin`, `pass`: `deadbeef`})
	req := httptest.NewRequest(http.MethodPost, `/api/login`, bytes.NewReader(body))
	req.Header.Set(`Content-Type`, `application/json`)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = req
	h.Login(c)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("状态码 = %d, want 503: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `验证码服务不可用`) {
		t.Fatalf("响应未说明验证码服务不可用: %s", rec.Body.String())
	}
}

func TestCaptchaEndpointRejectsWhenUnavailable(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &Handler{captcha: nil}
	req := httptest.NewRequest(http.MethodGet, `/api/auth/captcha`, nil)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = req
	h.Captcha(c)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("状态码 = %d, want 503: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get(`Cache-Control`); strings.Compare(got, `no-store`) != 0 {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if !strings.Contains(rec.Body.String(), `验证码服务不可用`) {
		t.Fatalf("响应未说明验证码服务不可用: %s", rec.Body.String())
	}
}
