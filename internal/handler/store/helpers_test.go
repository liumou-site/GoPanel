package store

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func strPtr(s string) *string { return &s }

func storeContext(t *testing.T, query string) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/store"+query, nil)
	return c, w
}

func TestOptQuery(t *testing.T) {
	cases := []struct {
		query string
		want  *string
	}{
		{"", nil},
		{"?k=%20%20", nil},
		{"?k=docker", strPtr("docker")},
		{"?k=%20docker%20", strPtr("docker")},
	}
	for _, tc := range cases {
		c, _ := storeContext(t, tc.query)
		got := optQuery(c, "k")
		if (got == nil) != (tc.want == nil) {
			t.Errorf("optQuery(%q) = %v，期望 %v", tc.query, got, tc.want)
			continue
		}
		if got != nil && strings.Compare(*got, *tc.want) != 0 {
			t.Errorf("optQuery(%q) = %q，期望 %q", tc.query, *got, *tc.want)
		}
	}
}

func TestOptBoolQuery(t *testing.T) {
	cases := []struct {
		query string
		want  interface{}
	}{
		{"", nil},
		{"?k=TRUE", true},
		{"?k=true", true},
		{"?k=false", false},
		{"?k=FALSE", false},
		{"?k=1", nil},
		{"?k=random", nil},
	}
	for _, tc := range cases {
		c, _ := storeContext(t, tc.query)
		got := optBoolQuery(c, "k")
		switch want := tc.want.(type) {
		case nil:
			if got != nil {
				t.Errorf("optBoolQuery(%q) = %v，期望 nil", tc.query, *got)
			}
		case bool:
			if got == nil || *got != want {
				t.Errorf("optBoolQuery(%q) = %v，期望 %v", tc.query, got, want)
			}
		}
	}
}

func TestContentDisposition(t *testing.T) {
	c, w := storeContext(t, "")
	contentDisposition(c, "apps-export.zip")
	got := w.Header().Get("Content-Disposition")
	if !strings.Contains(got, `attachment; filename="apps-export.zip"`) {
		t.Fatalf("缺少 ASCII 文件名: %q", got)
	}
	if !strings.Contains(got, "filename*=UTF-8''apps-export.zip") {
		t.Fatalf("缺少 filename* 兜底: %q", got)
	}

	c2, w2 := storeContext(t, "")
	contentDisposition(c2, "应用清单.zip")
	got2 := w2.Header().Get("Content-Disposition")
	// 与实现口径一致：filename= 保留原文，filename*= 用 PathEscape 编码非 ASCII
	if !strings.Contains(got2, `filename="应用清单.zip"`) {
		t.Fatalf("ASCII 段应保留原文件名: %q", got2)
	}
	if !strings.Contains(got2, "filename*=UTF-8''%E5%BA%94%E7%94%A8%E6%B8%85%E5%8D%95.zip") {
		t.Fatalf("filename* 段应做 URL 编码: %q", got2)
	}
}

func TestAtoi(t *testing.T) {
	c, _ := storeContext(t, "?page=3")
	if got := atoi(c, "page"); got != 3 {
		t.Errorf("atoi(3) = %d", got)
	}
	c2, _ := storeContext(t, "?page=abc")
	if got := atoi(c2, "page"); got != 0 {
		t.Errorf("非法值应回退 0，实际 %d", got)
	}
}
