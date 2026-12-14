// logfields_test.go 响应库日志字段注入的行为验证。
package middleware

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
)

// testCtx 构造带 UA 与错误链的测试上下文。
func testCtx(t *testing.T, ua string, rootErr string) *gin.Context {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, `/api/test`, nil)
	if strings.Compare(ua, ``) != 0 {
		c.Request.Header.Set(`User-Agent`, ua)
	}
	if strings.Compare(rootErr, ``) != 0 {
		_ = c.Error(errString(rootErr))
	}
	return c
}

type errString string

func (e errString) Error() string { return string(e) }

func TestResponseLogFields_FullFields(t *testing.T) {
	c := testCtx(t, `gopanel-test/1.0`, `数据库连接超时`)
	fields := responseLogFields(c)

	got := map[string]string{}
	for _, a := range fields {
		got[a.Key] = a.Value.String()
	}
	if got[`client_ip`] == `` {
		t.Fatalf(`client_ip 不应为空: %v`, fields)
	}
	if got[`user_agent`] != `gopanel-test/1.0` {
		t.Fatalf(`user_agent 不符: %v`, fields)
	}
	if got[`detail`] != `数据库连接超时` {
		t.Fatalf(`detail 应取错误链最深一层根因: %v`, fields)
	}
}

func TestResponseLogFields_NilContext(t *testing.T) {
	if fields := responseLogFields(nil); fields != nil {
		t.Fatalf(`nil 上下文应返回 nil: %v`, fields)
	}
	// 无 Request 的上下文同样返回 nil
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	if fields := responseLogFields(c); fields != nil {
		t.Fatalf(`缺 Request 应返回 nil: %v`, fields)
	}
}

func TestResponseLogFields_UATruncated(t *testing.T) {
	long := strings.Repeat(`X`, 500)
	c := testCtx(t, long, ``)
	fields := responseLogFields(c)
	for _, a := range fields {
		if a.Key == `user_agent` && len(a.Value.String()) != 200 {
			t.Fatalf(`user_agent 应截断到 200 字符: %d`, len(a.Value.String()))
		}
	}
}

func TestResponseLogFields_NoUA(t *testing.T) {
	c := testCtx(t, ``, ``)
	fields := responseLogFields(c)
	if len(fields) != 1 || fields[0].Key != `client_ip` {
		t.Fatalf(`无 UA / 无错误链时应只有 client_ip: %v`, fields)
	}
}

// TestSetupResponseLogFields 注册后响应库错误日志应带出宿主字段。
func TestSetupResponseLogFields(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() {
		slog.SetDefault(old)
		response.ClearLogFieldsProvider()
	})

	SetupResponseLogFields()
	c := testCtx(t, `gopanel-test/2.0`, `根因细节`)
	response.ErrorResponse(c, http.StatusInternalServerError, `内部错误`)

	var m map[string]any
	if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
		t.Fatalf(`日志应为 JSON: %v`, err)
	}
	if m[`client_ip`] == `` || m[`client_ip`] == nil {
		t.Fatalf(`错误日志应带 client_ip: %v`, m)
	}
	if m[`user_agent`] != `gopanel-test/2.0` {
		t.Fatalf(`错误日志应带 user_agent: %v`, m)
	}
	if m[`detail`] != `根因细节` {
		t.Fatalf(`错误日志应带 detail 根因: %v`, m)
	}
	if m[`level`] != `ERROR` {
		t.Fatalf(`500 应记 ERROR 级别: %v`, m)
	}
}
