package sshfs

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestParseID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		id      string
		want    uint
		wantOK  bool
		want400 bool
	}{
		{"12", 12, true, false},
		{"0", 0, true, false},
		{"abc", 0, false, true},
		{"12abc", 0, false, true},
		{"", 0, false, true},
	}
	for _, tc := range cases {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Params = gin.Params{{Key: "id", Value: tc.id}}
		c.Request = httptest.NewRequest("GET", "/x", nil)
		got, ok := parseID(c)
		if ok != tc.wantOK || got != tc.want {
			t.Errorf("parseID(%q) = (%d,%v)，期望 (%d,%v)", tc.id, got, ok, tc.want, tc.wantOK)
		}
		if tc.want400 && w.Code != http.StatusBadRequest {
			t.Errorf("非法 ID 应写 400，实际 %d", w.Code)
		}
	}
}
