package frontend

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
)

// testAssets 测试用 SPA 产物：带哈希名的 JS/CSS、图片与 index.html。
var testAssets = fstest.MapFS{
	"index.html":       &fstest.MapFile{Data: []byte("<html>spa</html>")},
	"assets/app-1.js":  &fstest.MapFile{Data: []byte("console.log(1)")},
	"assets/app-1.css": &fstest.MapFile{Data: []byte("body{}")},
	"favicon.ico":      &fstest.MapFile{Data: []byte("ico")},
	"assets/logo.png":  &fstest.MapFile{Data: []byte("png")},
	"nested/deep.html": &fstest.MapFile{Data: []byte("<html>deep</html>")},
	"assets/note.txt":  &fstest.MapFile{Data: []byte("txt")},
}

// newEngine 构造与 internal/server 一致的最小 gin 引擎（NoRoute = SPA 处理器）。
func newEngine(fsys fs.FS) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.GET("/healthz", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	e.NoRoute(New(Params{FS: fsys}))
	return e
}

func do(e http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestSPAStaticAndFallback(t *testing.T) {
	e := newEngine(testAssets)
	cases := []struct {
		path   string
		status int
		body   string
	}{
		{"/", http.StatusOK, "<html>spa</html>"},
		{"/index.html", http.StatusOK, "<html>spa</html>"},
		{"/assets/app-1.js", http.StatusOK, "console.log(1)"},
		{"/assets/app-1.css", http.StatusOK, "body{}"},
		{"/favicon.ico", http.StatusOK, "ico"},
		{"/assets/note.txt", http.StatusOK, "txt"},
		{"/nested/deep.html", http.StatusOK, "<html>deep</html>"},
		// 前端路由：无扩展名、不存在 → 回退 index.html
		{"/login", http.StatusOK, "<html>spa</html>"},
		{"/manager/container/detail/42", http.StatusOK, "<html>spa</html>"},
		// 带静态扩展名的缺失文件 → 404
		{"/assets/nope.js", http.StatusNotFound, ""},
		{"/missing.css", http.StatusNotFound, ""},
	}
	for _, tc := range cases {
		rec := do(e, tc.path)
		if rec.Code != tc.status {
			t.Errorf("%s: status = %d, want %d", tc.path, rec.Code, tc.status)
			continue
		}
		if strings.Compare(tc.body, "") != 0 && strings.Compare(rec.Body.String(), tc.body) != 0 {
			t.Errorf("%s: body = %q, want %q", tc.path, rec.Body.String(), tc.body)
		}
	}
}

func TestSPAContentType(t *testing.T) {
	e := newEngine(testAssets)
	cases := map[string]string{
		"/":                 "text/html; charset=utf-8",
		"/index.html":       "text/html; charset=utf-8",
		"/assets/app-1.css": "text/css; charset=utf-8",
		"/assets/logo.png":  "image/png",
	}
	for path, want := range cases {
		rec := do(e, path)
		if got := rec.Header().Get("Content-Type"); strings.Compare(got, want) != 0 {
			t.Errorf("%s: Content-Type = %q, want %q", path, got, want)
		}
	}
}

// TestSPACachePolicy 入口不缓存、带哈希产物强缓存。
//
// 回归点：入口若被浏览器缓存，升级后仍会去请求已被替换掉的 assets/<名>-hash.js，
// 表现为整页「静态资源加载失败」、样式表 MIME 被拒、懒加载路由 404。
func TestSPACachePolicy(t *testing.T) {
	e := newEngine(testAssets)
	cases := map[string]string{
		"/":                 cacheEntry,
		"/index.html":       cacheEntry,
		"/login":            cacheEntry, // SPA 回退（前端路由）同样不得缓存
		"/manager/tasks":    cacheEntry,
		"/assets/app-1.js":  cacheHashed,
		"/assets/app-1.css": cacheHashed,
		"/assets/logo.png":  cacheHashed,
		"/favicon.ico":      cacheStatic,
	}
	for path, want := range cases {
		rec := do(e, path)
		if got := rec.Header().Get("Cache-Control"); strings.Compare(got, want) != 0 {
			t.Errorf("%s: Cache-Control = %q, want %q", path, got, want)
		}
	}
}

// TestSPAMissingAssetIsNotFound 缺失产物返回 404 且不回退 index.html：
// 返回 HTML 会被浏览器按 MIME 拒绝，掩盖「产物已更新、旧文件不存在」的真实原因。
func TestSPAMissingAssetIsNotFound(t *testing.T) {
	e := newEngine(testAssets)
	for _, p := range []string{"/assets/Upgrade-B-JMG2MO.css", "/assets/gone.js"} {
		rec := do(e, p)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", p, rec.Code)
		}
		if body := rec.Body.String(); strings.Contains(body, "<html>") {
			t.Errorf("%s: 不应回退 index.html，实际 body=%q", p, body)
		}
	}
}

func TestSPAAPIUntouched(t *testing.T) {
	// /api/* 不在 SPA 职责内：处理器直接 c.Next()，不写响应体
	e := newEngine(testAssets)
	rec := do(e, "/api/user/info")
	// 处理器 c.Next() 后无人接管，落到 gin 默认 404（而非 SPA 的 index.html）
	if strings.Compare(rec.Body.String(), "<html>spa</html>") == 0 || strings.Compare(rec.Body.String(), "console.log(1)") == 0 {
		t.Errorf("/api 请求被 SPA 处理了：status=%d body=%q", rec.Code, rec.Body.String())
	}
}

func TestSPAHealthzUntouched(t *testing.T) {
	e := newEngine(testAssets)
	if rec := do(e, "/healthz"); strings.Compare(rec.Body.String(), "ok") != 0 {
		t.Errorf("/healthz 被 SPA 覆盖：%q", rec.Body.String())
	}
}

func TestSPANoAssets(t *testing.T) {
	// 未注入资源（嵌入产物缺失）：所有路径 404，且不 panic
	e := newEngine(nil)
	for _, p := range []string{"/", "/login", "/assets/app.js"} {
		if rec := do(e, p); rec.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", p, rec.Code)
		}
	}
}

func TestCleanPath(t *testing.T) {
	cases := map[string]string{
		"/":                 "",
		"/index.html":       "index.html",
		"//assets//a.js":    "assets/a.js",
		"/a/./b":            "a/b",
		"/../../etc/passwd": "etc/passwd",
		"/a/../../b":        "b",
	}
	for in, want := range cases {
		if got := cleanPath(in); strings.Compare(got, want) != 0 {
			t.Errorf("cleanPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSPAPathTraversalCannotEscape(t *testing.T) {
	// 越权尝试只会归一到 FS 根内（不存在 → 回退 index.html），不得读到真实文件
	e := newEngine(testAssets)
	for _, p := range []string{
		"/../../../../etc/passwd",
		"/assets/../../../../etc/passwd",
		"/..%2f..%2fetc/passwd",
	} {
		rec := do(e, p)
		if rec.Code == http.StatusOK && strings.Compare(rec.Body.String(), "<html>spa</html>") != 0 {
			t.Errorf("%s: 疑似越权读取：%q", p, rec.Body.String())
		}
	}
}
