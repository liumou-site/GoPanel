package proxy

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liuyi178/library/response"
)

func TestConfigSyncTypeOf(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"nginx", "nginx"},
		{"openresty", "nginx"}, // 与 nginx 同格式
		{"caddy", "caddy"},
		{"", "caddy"},
		{"unknown", "caddy"},
		{"NGINX", "caddy"}, // 严格匹配
	}
	for _, tc := range cases {
		if got := configSyncTypeOf(tc.in); strings.Compare(got, tc.want) != 0 {
			t.Errorf("configSyncTypeOf(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}

func TestStrPtr(t *testing.T) {
	p := strPtr("hello")
	if p == nil || strings.Compare(*p, "hello") != 0 {
		t.Fatalf("strPtr() = %v", p)
	}
	empty := strPtr("")
	if empty == nil || strings.Compare(*empty, "") != 0 {
		t.Fatal("空串也应返回非 nil 指针")
	}
}

// TestProxyErrorSiteCodes 站点目录与写盘错误应按业务码返回可执行的中文提示。
func TestProxyErrorSiteCodes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name    string
		err     error
		status  int
		message string
	}{
		{
			name:    `静态目录不存在`,
			err:     berrors.New(berrors.CodeSiteRootMissing, `根目录不存在`),
			status:  http.StatusConflict,
			message: `根目录不存在`,
		},
		{
			name:    `静态目录未挂载`,
			err:     berrors.New(berrors.CodeSiteRootNotMounted, `目录未被容器挂载`),
			status:  http.StatusConflict,
			message: `目录未被容器挂载`,
		},
		{
			name:    `写盘阶段失败`,
			err:     berrors.New(berrors.CodeSiteApplyFailed, `站点配置写盘失败（目标 caddy@docker:web）：配置检查未通过`),
			status:  http.StatusInternalServerError,
			message: `配置检查未通过`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			proxyError(c, tc.err, `新增网站失败`)
			if w.Code != tc.status {
				t.Fatalf(`HTTP 状态 = %d，期望 %d`, w.Code, tc.status)
			}
			var body response.Response
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatalf(`响应解析失败: %v`, err)
			}
			if !strings.Contains(body.Message, tc.message) {
				t.Fatalf(`提示缺少 %q: %s`, tc.message, body.Message)
			}
			if !strings.Contains(body.Message, string(berrors.CodeOf(tc.err))) {
				t.Fatalf(`提示应带业务码: %s`, body.Message)
			}
		})
	}
}

// TestProxyErrorFallback 未归类错误仍保留中性「网站」文案，不再误导为反向代理。
func TestProxyErrorFallback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	proxyError(c, errors.New(`boom`), `新增网站失败`)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf(`HTTP 状态 = %d，期望 500`, w.Code)
	}
	var body response.Response
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf(`响应解析失败: %v`, err)
	}
	if !strings.Contains(body.Message, `新增网站失败`) || !strings.Contains(body.Message, `boom`) {
		t.Fatalf(`应返回中性动作文案并附带实际原因，实际 = %q`, body.Message)
	}
}
