// Package frontend 以 http.FS 提供前端 SPA（gin 版静态处理器）。
//
// 本包**不含任何 go:embed 指令**：SPA 产物由 frontend 包（仓库根的 frontend/embed.go）
// 嵌入，仓库根 main.go 调用 frontend.Assets() 后经
// server.WithAssets 注入到本处理器。这样 go:embed 的路径约束（只能嵌入本包目录及其
// 子目录、不允许 `..`）只影响 frontend 包一处，而本包只依赖 gin，可被
// internal/server 安心导入而不构成 import cycle。
//
// 资源解析顺序由 internal/server 决定（见其 WithAssets / WithAssetsDir）：
// 磁盘目录优先、嵌入 FS 兜底，因此本地源码运行改完产物即时生效。
package frontend

import (
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

// staticExts 静态资源扩展名，不存在时返回 404 而不是回退到 index.html
var staticExts = map[string]bool{
	".js": true, ".css": true, ".png": true, ".jpg": true,
	".jpeg": true, ".gif": true, ".svg": true, ".ico": true,
	".woff": true, ".woff2": true, ".ttf": true, ".eot": true,
	".map": true, ".webp": true, ".mp4": true, ".webm": true,
	".json": true, ".txt": true, ".xml": true,
}

// 缓存策略：入口 HTML 与「带内容哈希的产物」必须区别对待。
//
// 浏览器若缓存了 index.html，升级后面板会继续按旧清单去请求
// assets/<名>-<旧 hash>.js|css——这些文件已被新构建替换掉，于是整页报
// 「静态资源加载失败」、样式表因 MIME 不符被拒、懒加载路由直接 404。
// 所以：入口不缓存，产物强缓存。
const (
	// cacheEntry 入口 HTML / SPA 回退：不缓存，保证每次拿到最新产物清单
	cacheEntry = `no-store`
	// cacheHashed 带内容哈希的产物（Vite 输出到 assets/）：内容变了文件名就变，可长期强缓存
	cacheHashed = `public, max-age=31536000, immutable`
	// cacheStatic 其余静态文件（favicon、logo 等未带哈希者）：每次校验
	cacheStatic = `no-cache`
)

// cachePolicyFor 按产物路径给出缓存策略
func cachePolicyFor(name string) string {
	// Vite 的打包产物一律带内容哈希并落在 assets/ 下，可长期强缓存
	if strings.HasPrefix(name, "assets/") {
		return cacheHashed
	}
	if strings.Compare(name, "index.html") == 0 {
		return cacheEntry
	}
	// public/ 目录原样拷贝的文件（favicon、logo 等）名字不含哈希：必须每次校验
	return cacheStatic
}

// Params 处理器参数。
type Params struct {
	// FS SPA 资源文件系统（根即产物目录，如 index.html 就在根下）。
	//
	// 通常由入口注入：frontend.Assets()（go:embed 产物），或 os.DirFS("<产物目录>")
	// （本地源码运行、读磁盘上的实时产物）。nil 时等价于空资源，仅回退 404。
	FS fs.FS
}

// New 构造 SPA 静态文件 gin 处理器（/api/* 路径不处理）。
//
// 顶层文件不存在时回退到 index.html（支持前端路由）；带静态扩展名的路径直接 404。
func New(p Params) gin.HandlerFunc {
	assets := p.FS
	if assets == nil {
		assets = emptyFS{}
	}
	return func(c *gin.Context) {
		reqPath := c.Request.URL.Path
		// API 请求不处理
		if strings.HasPrefix(reqPath, "/api/") || strings.Compare(reqPath, "/api") == 0 {
			c.Next()
			return
		}

		// 清理路径：去掉首尾斜杠，防止 `..` 越权读取
		name := cleanPath(reqPath)
		if strings.Compare(name, "") == 0 {
			name = "index.html"
		}

		// 1) 尝试直接提供静态文件
		if serveAsset(c, assets, name, cachePolicyFor(name)) {
			return
		}

		// 2) 文件不存在：有静态扩展名的请求返回 404
		//
		// 这里绝不回退 index.html：把 HTML 当 JS/CSS 返回会让浏览器报 MIME 错误，
		// 掩盖「产物已更新、旧文件已不存在」这一真实原因。
		if ext := path.Ext(name); strings.Compare(ext, "") != 0 && staticExts[ext] {
			c.Status(http.StatusNotFound)
			return
		}

		// 3) 回退到 index.html（SPA 前端路由），同样不缓存
		if !serveAsset(c, assets, "index.html", cacheEntry) {
			c.Status(http.StatusNotFound)
		}
	}
}

// serveAsset 以流式方式输出产物文件（不把整文件读进内存）。
//
// 用 http.ServeContent 而不是 c.Data：它按 io.ReadSeeker 分块写出，
// 并负责 Range / If-Modified-Since / HEAD——大体积 JS（单文件可到 500KB+）
// 在高并发下不会形成「每请求一份 []byte」的内存峰值。
// 目标不是常规文件（目录 / 自定义 FS）时退回读取整文件，保持行为一致。
func serveAsset(c *gin.Context, assets fs.FS, name, cachePolicy string) bool {
	file, err := assets.Open(name)
	if err != nil {
		return false
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil || info.IsDir() {
		return false
	}
	c.Header("Cache-Control", cachePolicy)
	c.Header("Content-Type", contentType(name))
	if seeker, ok := file.(io.ReadSeeker); ok {
		http.ServeContent(c.Writer, c.Request, name, info.ModTime(), seeker)
		return true
	}
	data, err := io.ReadAll(file)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return true
	}
	c.Data(http.StatusOK, contentType(name), data)
	return true
}

// cleanPath 把请求路径规范化为 FS 内相对路径（越界片段一律丢弃）。
func cleanPath(urlPath string) string {
	cleaned := path.Clean("/" + strings.TrimPrefix(urlPath, "/"))
	cleaned = strings.TrimPrefix(cleaned, "/")
	if strings.Compare(cleaned, ".") == 0 {
		return ""
	}
	// path.Clean 已消解 `..`；此处再挡一次，避免不同实现下的越界读取
	if strings.HasPrefix(cleaned, "../") || strings.Compare(cleaned, "..") == 0 {
		return ""
	}
	return cleaned
}

// contentType 依据扩展名推断 Content-Type
func contentType(name string) string {
	if ct := mime.TypeByExtension(filepath.Ext(name)); strings.Compare(ct, "") != 0 {
		return ct
	}
	return "application/octet-stream"
}

// emptyFS 空文件系统：无 SPA 产物时的兜底（任何读取都返回不存在）。
type emptyFS struct{}

// Open 实现 fs.FS：始终返回「文件不存在」。
func (emptyFS) Open(string) (fs.File, error) { return nil, fs.ErrNotExist }
