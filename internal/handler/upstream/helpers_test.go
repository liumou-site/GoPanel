package upstream

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestStrPtr(t *testing.T) {
	p := strPtr("nginx")
	if p == nil || strings.Compare(*p, "nginx") != 0 {
		t.Fatalf("strPtr() = %v", p)
	}
	if e := strPtr(""); e == nil || strings.Compare(*e, "") != 0 {
		t.Fatal("空串也应返回非 nil 指针")
	}
}

func TestAtoi(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		query string
		want  int
	}{
		{"", 0},
		{"?page=3", 3},
		{"?page=abc", 0},
		{"?page=-2", -2}, // params.Int 只在非法时回退，负数是合法 int
	}
	for _, tc := range cases {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/x"+tc.query, nil)
		if got := atoi(c, "page"); got != tc.want {
			t.Errorf("atoi(%q) = %d，期望 %d", tc.query, got, tc.want)
		}
	}
}
