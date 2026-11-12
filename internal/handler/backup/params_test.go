package backup

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func backupContext(t *testing.T, query string) *gin.Context {
	t.Helper()
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/x"+query, nil)
	return c
}

func TestUintQuery(t *testing.T) {
	cases := []struct {
		query string
		want  uint
	}{
		{"", 0},
		{"?id=5", 5},
		{"?id=0", 0},
		{"?id=-1", 0},
		{"?id=abc", 0},
		{"?id=12abc", 0},
	}
	for _, tc := range cases {
		if got := uintQuery(backupContext(t, tc.query), "id"); got != tc.want {
			t.Errorf("uintQuery(%q) = %d，期望 %d", tc.query, got, tc.want)
		}
	}
}

func TestIntQuery(t *testing.T) {
	cases := []struct {
		query    string
		fallback int
		want     int
	}{
		{"", 10, 10},
		{"?n=5", 10, 5},
		{"?n=0", 10, 10},
		{"?n=-3", 10, 10},
		{"?n=abc", 10, 10},
		{"?n=7", 99, 7},
	}
	for _, tc := range cases {
		if got := intQuery(backupContext(t, tc.query), "n", tc.fallback); got != tc.want {
			t.Errorf("intQuery(%q,%d) = %d，期望 %d", tc.query, tc.fallback, got, tc.want)
		}
	}
}
