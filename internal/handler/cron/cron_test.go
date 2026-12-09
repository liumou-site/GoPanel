package cron

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestJobID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		query string
		want  string
	}{
		{"", ""},
		{"?id=job-1", "job-1"},
		{"?id=%20%20job-1%20%20", "job-1"},
		{"?other=x", ""},
	}
	for _, tc := range cases {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/x"+tc.query, nil)
		if got := jobID(c); strings.Compare(got, tc.want) != 0 {
			t.Errorf("jobID(%q) = %q，期望 %q", tc.query, got, tc.want)
		}
	}
}
