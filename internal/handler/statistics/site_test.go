// site_test.go 统计站 SPA 托管的 HTTP 级行为：回退、404、磁盘优先与缓存策略。
//
// 纯函数（路径清洗 / 缓存策略 / Content-Type）已在 helpers_test.go 覆盖；
// 这里用 httptest 验证 Site.Handler() 的完整分发行为。
package statistics

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
)

// writeSiteFile 在磁盘产物目录里写一个文件（自动建目录）。
func writeSiteFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("创建目录失败: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写入文件失败: %v", err)
	}
}

// newSiteEngine 装配一个只挂统计站兜底路由的 gin 引擎。
func newSiteEngine(t *testing.T, site *Site) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.NoRoute(site.Handler())
	return e
}

// getSite 发一次 GET 并返回 recorder。
func getSite(e *gin.Engine, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

// siteFixture 常规产物目录：入口 + 带哈希资源 + 普通静态文件。
func siteFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeSiteFile(t, dir, `index.html`, `<html><body>statistics</body></html>`)
	writeSiteFile(t, dir, `assets/app-a1b2c3.js`, `console.log("app")`)
	writeSiteFile(t, dir, `favicon.ico`, `icon`)
	return dir
}

// TestSiteHandlerServesFiles 命中静态文件按扩展名回内容与缓存策略。
func TestSiteHandlerServesFiles(t *testing.T) {
	e := newSiteEngine(t, NewSite(SiteParams{Dir: siteFixture(t)}))

	rec := getSite(e, `/`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `statistics`) {
		t.Fatalf("入口页应 200 且返回 index 内容: %d %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get(`Cache-Control`); strings.Compare(got, siteCacheEntry) != 0 {
		t.Fatalf("入口页缓存策略应为 no-store，实际 %q", got)
	}

	rec = getSite(e, `/assets/app-a1b2c3.js`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `console.log`) {
		t.Fatalf("哈希资源应 200: %d %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get(`Cache-Control`); strings.Compare(got, siteCacheHashed) != 0 {
		t.Fatalf("哈希资源应强缓存，实际 %q", got)
	}
	if ct := rec.Header().Get(`Content-Type`); !strings.Contains(ct, `javascript`) {
		t.Fatalf("js 资源 Content-Type 应为 javascript，实际 %q", ct)
	}

	rec = getSite(e, `/favicon.ico`)
	if got := rec.Header().Get(`Cache-Control`); strings.Compare(got, siteCacheStatic) != 0 {
		t.Fatalf("普通静态文件应 no-cache，实际 %q", got)
	}
}

// TestSiteHandlerSPAFallback 无扩展名路径回退 index.html（SPA 前端路由）。
func TestSiteHandlerSPAFallback(t *testing.T) {
	e := newSiteEngine(t, NewSite(SiteParams{Dir: siteFixture(t)}))
	rec := getSite(e, `/some/frontend/route`)
	if rec.Code != http.StatusOK {
		t.Fatalf("SPA 路由应回退 index 并返回 200，实际 %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `statistics`) {
		t.Fatalf("回退内容应是 index.html: %s", rec.Body.String())
	}
	if got := rec.Header().Get(`Cache-Control`); strings.Compare(got, siteCacheEntry) != 0 {
		t.Fatalf("回退的 index 应按入口页缓存策略，实际 %q", got)
	}
}

// TestSiteHandlerMissingAsset404 带静态扩展名但不存在 → 404，绝不回退 HTML。
func TestSiteHandlerMissingAsset404(t *testing.T) {
	e := newSiteEngine(t, NewSite(SiteParams{Dir: siteFixture(t)}))
	rec := getSite(e, `/assets/missing-hash.js`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("缺失的 js 资源应 404，实际 %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), `statistics`) {
		t.Fatalf("404 不应回退 HTML（否则浏览器报 MIME 错误掩盖真实原因）: %s", rec.Body.String())
	}
}

// TestSiteHandlerDiskPriority 磁盘目录与嵌入产物同时存在时磁盘优先，
// 磁盘里没有的文件回退读取嵌入产物。
func TestSiteHandlerDiskPriority(t *testing.T) {
	dir := siteFixture(t) // 磁盘里只有 index / assets / favicon，没有 only-embed.html
	embed := fstest.MapFS{
		"index.html":      &fstest.MapFile{Data: []byte(`<html>embedded</html>`)},
		"only-embed.html": &fstest.MapFile{Data: []byte(`<html>embedded-only</html>`)},
	}
	e := newSiteEngine(t, NewSite(SiteParams{FS: embed, Dir: dir}))

	// 入口页：磁盘优先
	rec := getSite(e, `/`)
	if !strings.Contains(rec.Body.String(), `statistics`) || strings.Contains(rec.Body.String(), `embedded`) {
		t.Fatalf("磁盘目录应优先于嵌入产物: %s", rec.Body.String())
	}
	// 磁盘目录里没有、嵌入产物里有的文件 → 回退嵌入
	rec = getSite(e, `/only-embed.html`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `embedded-only`) {
		t.Fatalf("磁盘缺失的文件应回退嵌入产物: %d %s", rec.Code, rec.Body.String())
	}
}

// TestSiteAvailable 产物可用性判定：磁盘目录、嵌入 FS、双缺三种形态。
func TestSiteAvailable(t *testing.T) {
	if (&Site{embed: emptyFS{}}).Available() {
		t.Fatal("磁盘与嵌入双缺应不可用")
	}
	if !(&Site{embed: fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("x")}}}).Available() {
		t.Fatal("嵌入产物含 index.html 应可用")
	}
	if !NewSite(SiteParams{Dir: siteFixture(t)}).Available() {
		t.Fatal("磁盘目录存在应可用")
	}
	// 目录声明了但实际不存在 → 不可用
	if NewSite(SiteParams{Dir: filepath.Join(t.TempDir(), `missing`)}).Available() {
		t.Fatal("磁盘目录不存在应不可用")
	}
}

// TestSiteHandlerNoAssetsAtAll 双缺时页面 404（统计端只提供 API 的降级形态）。
func TestSiteHandlerNoAssetsAtAll(t *testing.T) {
	e := newSiteEngine(t, NewSite(SiteParams{}))
	rec := getSite(e, `/`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("无产物时入口页应 404，实际 %d", rec.Code)
	}
}
