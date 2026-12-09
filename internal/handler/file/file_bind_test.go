package file

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func fileContext(t *testing.T, target string) *gin.Context {
	t.Helper()
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/api/file"+target, nil)
	return c
}

func TestBoolQuery(t *testing.T) {
	cases := []struct {
		query string
		want  bool
	}{
		{"", false},
		{"?flag=1", true},
		{"?flag=true", true},
		{"?flag=TRUE", true},
		{"?flag=yes", true},
		{"?flag=on", true},
		{"?flag=%20ON%20", true},
		{"?flag=0", false},
		{"?flag=false", false},
		{"?flag=random", false},
	}
	for _, tc := range cases {
		if got := boolQuery(fileContext(t, tc.query), "flag"); got != tc.want {
			t.Errorf("boolQuery(%q) = %v，期望 %v", tc.query, got, tc.want)
		}
	}
}

func TestQueryParams(t *testing.T) {
	c := fileContext(t, "/api/file?path=/tmp&keyword=log&sort_by=size&desc=1&show_hidden=yes")
	p := queryParams(c)
	if strings.Compare(p.Path, "/tmp") != 0 || strings.Compare(p.Keyword, "log") != 0 || strings.Compare(p.SortBy, "size") != 0 || !p.Desc || !p.ShowHidden {
		t.Fatalf("queryParams() = %+v", p)
	}
}

func TestReadParams(t *testing.T) {
	cases := []struct {
		query string
		want  int64
	}{
		{"", 0},
		{"?max_bytes=1024", 1024},
		{"?max_bytes=%20512%20", 512},
		{"?max_bytes=abc", 0},
		{"?max_bytes=-1", 0},
		{"?max_bytes=0", 0},
	}
	for _, tc := range cases {
		c := fileContext(t, tc.query)
		if got := readParams(c, "/a.txt").MaxBytes; got != tc.want {
			t.Errorf("readParams(%q).MaxBytes = %d，期望 %d", tc.query, got, tc.want)
		}
	}
}

func TestBind(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/x", strings.NewReader(`{"path":"/tmp"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	var body struct {
		Path string `json:"path"`
	}
	if !bind(c, &body) || strings.Compare(body.Path, "/tmp") != 0 {
		t.Fatalf("合法 JSON 应绑定成功，实际 %+v", body)
	}

	c2, _ := gin.CreateTestContext(httptest.NewRecorder())
	c2.Request = httptest.NewRequest("POST", "/x", strings.NewReader(`{bad json`))
	c2.Request.Header.Set("Content-Type", "application/json")
	if bind(c2, &body) {
		t.Fatal("非法 JSON 应返回 false")
	}
}
