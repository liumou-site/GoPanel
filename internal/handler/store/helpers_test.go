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
