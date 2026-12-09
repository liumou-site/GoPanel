package statistics

import (
	"io/fs"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSplitIdents(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", []string{}},
		{"a,b,c", []string{"a", "b", "c"}},
		{" a , ,b, a ", []string{"a", "b"}},
		{"  ,  ", []string{}},
	}
	for _, tc := range cases {
		if got := splitIdents(tc.in); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("splitIdents(%q) = %v，期望 %v", tc.in, got, tc.want)
		}
	}

	// 超长标识丢弃
	if got := splitIdents("x," + strings.Repeat("a", 161) + ",y"); !reflect.DeepEqual(got, []string{"x", "y"}) {
		t.Fatalf("超长标识应被丢弃，实际 %v", got)
	}
	// 上限 200
	var parts []string
	for i := 0; i < 250; i++ {
		parts = append(parts, "id"+strings.Repeat("x", i%3)+string(rune('a'+i%26))+strings.Repeat("0", i/26))
	}
	if got := len(splitIdents(strings.Join(parts, ","))); got > 200 {
		t.Fatalf("splitIdents 应限制在 200 个，实际 %d", got)
	}
}

func TestQueryInt(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		query string
		want  int
	}{
		{"", 0},
		{"?n=5", 5},
		{"?n=%20%37%20", 7}, // 带空白的合法整数，queryInt 应 Trim 后解析
		{"?n=abc", 0},
		{"?n=-3", -3},
	}
	for _, tc := range cases {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/x"+tc.query, nil)
		if got := queryInt(c, "n"); got != tc.want {
			t.Errorf("queryInt(%q) = %d，期望 %d", tc.query, got, tc.want)
		}
	}
}

func TestCleanSitePath(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"/", ""},
		{".", ""},
		{"/index.html", "index.html"},
		{"assets/a.js", "assets/a.js"},
		{"/a/../b", "b"},
		// path.Clean 先消掉 ..，越界片段不会穿透到 FS 之外，只留下相对部分
		{"/../../etc/passwd", "etc/passwd"},
		{"..", ""},
	}
	for _, tc := range cases {
		if got := cleanSitePath(tc.in); strings.Compare(got, tc.want) != 0 {
			t.Errorf("cleanSitePath(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}

func TestSiteCachePolicy(t *testing.T) {
	if got := siteCachePolicy("assets/a.hash.js"); strings.Compare(got, siteCacheHashed) != 0 {
		t.Errorf("assets 路径应为 hashed 策略，实际 %q", got)
	}
	if got := siteCachePolicy("index.html"); strings.Compare(got, siteCacheEntry) != 0 {
		t.Errorf("index.html 应为 entry 策略，实际 %q", got)
	}
	if got := siteCachePolicy("logo.svg"); strings.Compare(got, siteCacheStatic) != 0 {
		t.Errorf("其它静态资源应为 static 策略，实际 %q", got)
	}
}

func TestSiteStaticExt(t *testing.T) {
	for _, ext := range []string{".js", ".CSS", ".png", ".woff2", ".map", ".json", ".txt", ".xml"} {
		if !siteStaticExt(ext) {
			t.Errorf("siteStaticExt(%q) 应为 true", ext)
		}
	}
	for _, ext := range []string{"", ".html", ".php", ".exe"} {
		if siteStaticExt(ext) {
			t.Errorf("siteStaticExt(%q) 应为 false", ext)
		}
	}
}

func TestSiteContentType(t *testing.T) {
	if got := siteContentType("a.js"); !strings.Contains(got, "javascript") {
		t.Errorf("a.js 的 Content-Type = %q", got)
	}
	if got := siteContentType("unknown.zzzz"); strings.Compare(got, "application/octet-stream") != 0 {
		t.Errorf("未知扩展名应兜底 octet-stream，实际 %q", got)
	}
}

func TestEmptyFS(t *testing.T) {
	f, err := emptyFS{}.Open("anything")
	if f != nil || err != fs.ErrNotExist {
		t.Fatalf("emptyFS.Open 应返回 (nil, fs.ErrNotExist)，实际 (%v,%v)", f, err)
	}
}
