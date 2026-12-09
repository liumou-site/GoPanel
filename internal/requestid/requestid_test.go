package requestid

import (
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func testContext(t *testing.T) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/ping", nil)
	return c, w
}

func TestGenerate(t *testing.T) {
	seen := make(map[string]bool, 200)
	for i := 0; i < 200; i++ {
		id := Generate()
		if len(id) != 32 {
			t.Fatalf("Generate 返回 %q，长度 %d，期望 16 字节 hex（32 字符）", id, len(id))
		}
		if _, err := hex.DecodeString(id); err != nil {
			t.Fatalf("Generate 返回非 hex 字符 %q: %v", id, err)
		}
		if seen[id] {
			t.Fatalf("Generate 第 %d 次生成了重复 ID %q", i, id)
		}
		seen[id] = true
	}
}

func TestMiddlewareGeneratesAndExposes(t *testing.T) {
	c, w := testContext(t)

	Middleware()(c)

	rid := FromContext(c)
	if strings.Compare(rid, "") == 0 {
		t.Fatal("中间件未把生成的 ID 写入 gin.Context")
	}
	if _, err := hex.DecodeString(rid); err != nil || len(rid) != 32 {
		t.Fatalf("生成的 ID 不是 16 字节 hex: %q (%v)", rid, err)
	}
	if got := w.Header().Get(RequestIDHeader); strings.Compare(got, rid) != 0 {
		t.Fatalf("响应头 %s = %q，期望与上下文一致的 %q", RequestIDHeader, got, rid)
	}
}

func TestMiddlewarePassesThroughIncomingID(t *testing.T) {
	c, w := testContext(t)
	c.Request.Header.Set(RequestIDHeader, "caller-trace-id")

	Middleware()(c)

	if got := FromContext(c); strings.Compare(got, "caller-trace-id") != 0 {
		t.Fatalf("上下文 ID = %q，期望原样透传 caller-trace-id", got)
	}
	if got := w.Header().Get(RequestIDHeader); strings.Compare(got, "caller-trace-id") != 0 {
		t.Fatalf("响应头 ID = %q，期望原样透传 caller-trace-id", got)
	}
}

func TestFromContextWithoutMiddleware(t *testing.T) {
	c, _ := testContext(t)
	if got := FromContext(c); strings.Compare(got, "") != 0 {
		t.Fatalf("未经中间件应返回空串，实际 %q", got)
	}
}

func TestFromContextRejectsNonString(t *testing.T) {
	c, _ := testContext(t)
	c.Set(RequestIDContextKey, 12345)
	if got := FromContext(c); strings.Compare(got, "") != 0 {
		t.Fatalf("上下文值非 string 时应返回空串，实际 %q", got)
	}
}
