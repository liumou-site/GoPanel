package hostnode

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestStrPtr(t *testing.T) {
	p := strPtr("node-1")
	if p == nil || strings.Compare(*p, "node-1") != 0 {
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
		{"?page=5", 5},
		{"?page=abc", 0},
		{"?page=0", 0},
	}
	for _, tc := range cases {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/x"+tc.query, nil)
		if got := atoi(c, "page"); got != tc.want {
			t.Errorf("atoi(%q) = %d，期望 %d", tc.query, got, tc.want)
		}
	}
}
