// site.go 统计前端（frontend/statistics 构建产物）的托管与路由分发。
//
// 统计端与面板是**同一个二进制**的两种部署形态，由 [statistics] enabled 开关区分：
//   - 开启：GET / → 统计站 SPA（公共统计页），/api/statistics/* 为上报与查询接口；
//   - 关闭：/ 交给面板自己的管理端 SPA 兜底（NoRoute），统计接口仍可调用但无人上报。
//
// 统计前端产物嵌入在 frontend 包（与面板 HTML 同一个 go:embed），磁盘目录
// frontend/statistics/dist 存在时优先读取 —— 本地源码运行改完前端即时生效。
package statistics

import (
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

// SiteParams 统计站托管参数。
type SiteParams struct {
	// FS 统计前端产物（嵌入的 frontend/statistics/dist；nil 时回退磁盘目录）
	FS fs.FS
	// Dir 磁盘产物目录（存在时优先读取，供本地源码运行热更新）
	Dir string
}

// 缓存策略（与面板 SPA 同口径）：入口不缓存，带哈希产物强缓存。
const (
	siteCacheEntry  = `no-store`
	siteCacheHashed = `public, max-age=31536000, immutable`
	siteCacheStatic = `no-cache`
)

// Site 统计前端的资源解析器（嵌入 FS 兜底 + 磁盘目录优先）。
type Site struct {
	embed fs.FS  // 嵌入产物
	dir   string // 磁盘产物目录（可为空）
	// missingOnce 首页缺失只告警一次（请求路径上的高频分支，避免刷屏）
	missingOnce sync.Once
}

// NewSite 构造资源解析器。
func NewSite(p SiteParams) *Site {
	a := &Site{dir: p.Dir}
	if p.FS != nil {
		a.embed = p.FS
	} else {
		a.embed = emptyFS{}
	}
	return a
}

// Available 是否真有前端产物可用（嵌入与磁盘都空 → 统计站只能提供 API）。
func (a *Site) Available() bool {
	if strings.Compare(a.dir, ``) != 0 {
		if info, err := os.Stat(a.dir); err == nil && info.IsDir() {
			return true
		}
	}
	_, err := fs.Stat(a.embed, `index.html`)
	return err == nil
}

// open 打开资源：磁盘目录优先（仅当目录真实存在），其次嵌入产物。
func (a *Site) open(name string) (fs.File, error) {
	if strings.Compare(a.dir, ``) != 0 {
		if info, err := os.Stat(a.dir); err == nil && info.IsDir() {
			if file, oerr := os.DirFS(a.dir).Open(name); oerr == nil {
				return file, nil
			}
		}
	}
	return a.embed.Open(name)
}

// serve 以流式方式输出文件（ServeContent 负责 Range / If-Modified-Since / HEAD，
// 避免把单文件 500KB+ 的产物整份读进内存）；命中返回 true。
// 第二个返回值用于「首页读不到」时把真实原因（缺产物 / 目录不可读）写进日志。
func (a *Site) serve(c *gin.Context, name, cachePolicy string) (bool, error) {
	file, err := a.open(name)
	if err != nil {
		return false, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return false, err
	}
	if info.IsDir() {
		return false, nil
	}
	c.Header(`Cache-Control`, cachePolicy)
	c.Header(`Content-Type`, siteContentType(name))
	if seeker, ok := file.(io.ReadSeeker); ok {
		http.ServeContent(c.Writer, c.Request, name, info.ModTime(), seeker)
		return true, nil
	}
	data, err := io.ReadAll(file)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return true, nil
	}
	c.Data(http.StatusOK, siteContentType(name), data)
	return true, nil
}

// Handler 统计站 SPA 处理器（未命中静态文件时回退 index.html）。
func (a *Site) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		name := cleanSitePath(c.Request.URL.Path)
		if strings.Compare(name, ``) == 0 {
			name = `index.html`
		}
		if served, _ := a.serve(c, name, siteCachePolicy(name)); served {
			return
		}
		// 带静态扩展名却不存在 → 404（绝不回退 HTML，否则浏览器报 MIME 错误掩盖真实原因）
		if ext := path.Ext(name); strings.Compare(ext, ``) != 0 && siteStaticExt(ext) {
			c.Status(http.StatusNotFound)
			return
		}
		if served, indexErr := a.serve(c, `index.html`, siteCacheEntry); served {
			return
		} else if indexErr != nil {
			// 首页都读不到 = 产物缺失或目录不可读：这条 404 是部署问题，
			// 但它是请求路径上的高频分支，只记一次（避免刷屏掩盖真正的错误）
			a.warnMissingIndexOnce(indexErr)
		}
		c.Status(http.StatusNotFound)
	}
}

// warnMissingIndexOnce 首页缺失只告警一次：带上目录与底层错误，
// 让「统计页 404」在日志里能区分「没构建产物」与「目录权限 / 磁盘问题」。
func (a *Site) warnMissingIndexOnce(err error) {
	a.missingOnce.Do(func() {
		logger.Warn(`统计站首页不可用，页面请求将返回 404`,
			zap.String(`dir`, a.dir), zap.Error(err))
	})
}

// cleanSitePath 把请求路径规范化为 FS 内相对路径（越界片段一律丢弃）。
func cleanSitePath(urlPath string) string {
	cleaned := path.Clean(`/` + strings.TrimPrefix(urlPath, `/`))
	cleaned = strings.TrimPrefix(cleaned, `/`)
	if strings.Compare(cleaned, `.`) == 0 {
		return ``
	}
	if strings.HasPrefix(cleaned, `../`) || strings.Compare(cleaned, `..`) == 0 {
		return ``
	}
	return cleaned
}

// siteCachePolicy 按产物路径给出缓存策略。
func siteCachePolicy(name string) string {
	if strings.HasPrefix(name, `assets/`) {
		return siteCacheHashed
	}
	if strings.Compare(name, `index.html`) == 0 {
		return siteCacheEntry
	}
	return siteCacheStatic
}

// siteStaticExt 是否为「不存在就该 404」的静态资源扩展名。
func siteStaticExt(ext string) bool {
	switch strings.ToLower(ext) {
	case `.js`, `.mjs`, `.css`, `.png`, `.jpg`, `.jpeg`, `.gif`, `.svg`, `.ico`,
		`.woff`, `.woff2`, `.ttf`, `.eot`, `.map`, `.webp`, `.json`, `.txt`, `.xml`:
		return true
	}
	return false
}

// siteContentType 依据扩展名推断 Content-Type。
func siteContentType(name string) string {
	if ct := mime.TypeByExtension(filepath.Ext(name)); strings.Compare(ct, ``) != 0 {
		return ct
	}
	return `application/octet-stream`
}

// emptyFS 空文件系统：无产物时的兜底（任何读取都返回不存在）。
type emptyFS struct{}

// Open 实现 fs.FS：始终返回「文件不存在」。
func (emptyFS) Open(string) (fs.File, error) { return nil, fs.ErrNotExist }
