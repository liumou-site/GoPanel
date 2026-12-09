package auth

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	authsvc "cnb.cool/liumou178/GoPanel/internal/auth"
)

func TestBearerToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		header string
		want   string
	}{
		{"", ""},
		{"Bearer abc123", "abc123"},
		{"bearer abc123", "abc123"}, // 大小写不敏感
		{"BEARER  abc123  ", "abc123"},
		{"Basic abc123", ""},
		{"Bearer", ""},
		{"Bearer ", ""},
	}
	for _, tc := range cases {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/x", nil)
		if strings.Compare(tc.header, "") != 0 {
			c.Request.Header.Set("Authorization", tc.header)
		}
		if got := bearerToken(c); strings.Compare(got, tc.want) != 0 {
			t.Errorf("bearerToken(%q) = %q，期望 %q", tc.header, got, tc.want)
		}
	}
}

func TestSetEntranceCookie(t *testing.T) {
	gin.SetMode(gin.TestMode)

	// 空入口不写 Cookie
	w0 := httptest.NewRecorder()
	c0, _ := gin.CreateTestContext(w0)
	c0.Request = httptest.NewRequest("GET", "/x", nil)
	setEntranceCookie(c0, "", false)
	if strings.Compare(w0.Header().Get("Set-Cookie"), "") != 0 {
		t.Fatal("空入口不应写 Cookie")
	}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/x", nil)
	setEntranceCookie(c, "/secret-entry", true)
	cookie := w.Result().Cookies()
	var found bool
	for _, ck := range cookie {
		if strings.Compare(ck.Name, authsvc.EntranceCookieName) != 0 {
			continue
		}
		found = true
		// gin 写 Cookie 时会对 value 做 URL 编码（= -> %3D），先还原再解 base64
		raw, uerr := url.QueryUnescape(ck.Value)
		if uerr != nil {
			t.Fatalf("Cookie 值 URL 解码失败: %v", uerr)
		}
		decoded, err := base64.StdEncoding.DecodeString(raw)
		if err != nil || strings.Compare(string(decoded), "/secret-entry") != 0 {
			t.Errorf("Cookie 值应是可解码的 base64，实际 %q (%v)", ck.Value, err)
		}
		if !ck.HttpOnly {
			t.Error("Entrance Cookie 应为 HttpOnly")
		}
		if !ck.Secure {
			t.Error("HTTPS 配置下 Entrance Cookie 应为 Secure")
		}
		if ck.SameSite != http.SameSiteStrictMode {
			t.Errorf("Entrance Cookie SameSite 应为 Strict，实际 %v", ck.SameSite)
		}
	}
	if !found {
		t.Fatalf("未写入 %s Cookie", authsvc.EntranceCookieName)
	}
}
