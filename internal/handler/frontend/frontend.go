// Package frontend 以 http.FS 提供前端 SPA（gin 版静态处理器）。
//
// 本包**不含任何 go:embed 指令**：SPA 产物由 frontend 包（仓库根的 frontend/embed.go）
// 嵌入，两个入口（根 main.go / cmd/gopanel/main.go）调用 frontend.Assets() 后经
// server.WithAssets 注入到本处理器。这样 go:embed 的路径约束（只能嵌入本包目录及其
// 子目录、不允许 `..`）只影响 frontend 包一处，而本包只依赖 gin，可被
// internal/server 安心导入而不构成 import cycle。
//
// 资源解析顺序由 internal/server 决定（见其 WithAssets / WithAssetsDir）：
// 磁盘目录优先、嵌入 FS 兜底，因此本地源码运行改完产物即时生效。
package frontend

import (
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
		if strings.HasPrefix(reqPath, "/api/") || reqPath == "/api" {
			c.Next()
			return
		}

		// 清理路径：去掉首尾斜杠，防止 `..` 越权读取
		name := cleanPath(reqPath)
		if name == "" {
			name = "index.html"
		}

		// 1) 尝试直接提供静态文件
		if data, err := fs.ReadFile(assets, name); err == nil {
			c.Data(http.StatusOK, contentType(name), data)
			return
		}

		// 2) 文件不存在：有静态扩展名的请求返回 404
		if ext := path.Ext(name); ext != "" && staticExts[ext] {
			c.Status(http.StatusNotFound)
			return
		}

		// 3) 回退到 index.html（SPA 前端路由）
		indexData, err := fs.ReadFile(assets, "index.html")
		if err != nil {
			c.Status(http.StatusNotFound)
			return
		}
		c.Data(http.StatusOK, "text/html; charset=utf-8", indexData)
	}
}

// cleanPath 把请求路径规范化为 FS 内相对路径（越界片段一律丢弃）。
func cleanPath(urlPath string) string {
	cleaned := path.Clean("/" + strings.TrimPrefix(urlPath, "/"))
	cleaned = strings.TrimPrefix(cleaned, "/")
	if cleaned == "." {
		return ""
	}
	// path.Clean 已消解 `..`；此处再挡一次，避免不同实现下的越界读取
	if strings.HasPrefix(cleaned, "../") || cleaned == ".." {
		return ""
	}
	return cleaned
}

// contentType 依据扩展名推断 Content-Type
func contentType(name string) string {
	if ct := mime.TypeByExtension(filepath.Ext(name)); ct != "" {
		return ct
	}
	return "application/octet-stream"
}

// emptyFS 空文件系统：无 SPA 产物时的兜底（任何读取都返回不存在）。
type emptyFS struct{}

// Open 实现 fs.FS：始终返回「文件不存在」。
func (emptyFS) Open(string) (fs.File, error) { return nil, fs.ErrNotExist }
