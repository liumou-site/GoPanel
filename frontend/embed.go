// Package frontend 嵌入管理端 SPA 产物（frontend/management/dist）。
//
// 说明：go:embed 只能嵌入本包目录及其子目录，不允许 `..`；管理端 vite 产物落在
// frontend/management/dist，因此 embed 指令写在本包，直接嵌入，不需要复制：
//
//	frontend/
//	├── embed.go              ← 本文件：//go:embed all:management/dist
//	├── management/dist/      ← 管理端 npm run build 的原始输出（不入库，见 .gitignore）
//	└── statistics/           ← 统计站前端（含独立入口用的 //go:embed all:dist）
//
// 统计站产物自 2026-11-17 起由 frontend/statistics 包单独嵌入：
// 统计端是独立二进制（cmd/statistics），面板二进制不再携带统计页资源。
//
// 本包只做「嵌入 + 暴露只读文件系统」，HTTP 处理见 internal/handler/frontend
// （依赖 gin，本包不引任何 HTTP 框架，因此入口可安全导入它而不构成 import cycle）。
//
// 仓库根 main.go 调用 Assets() 再把结果注入服务器：
//
//	go build -o GoPanel .              # 面板入口（仓库根）
//
// 干净检出下 dist 目录只有 .gitkeep，本文件提供空文件系统兜底。
package frontend

import (
	"embed"
	"io/fs"
)

// distFS 嵌入管理端前端产物（all: 前缀把隐藏文件一并嵌入）。
//
//go:embed all:management/dist
var distFS embed.FS

// assetsRoot 产物在嵌入 FS 内的目录（与磁盘上的相对路径一致）。
const assetsRoot = "management/dist"

// Assets 返回管理端 SPA 产物文件系统（相对根目录，可直接交给 http.FileServer 使用）。
//
// 取不到 management/dist 时回退到空文件系统——SPA 尚未构建或无嵌入时，
// 路由仍可注册，只是所有前端路径返回 404，而不是启动即 panic。
func Assets() fs.FS {
	sub, err := fs.Sub(distFS, assetsRoot)
	if err != nil {
		return emptyFS{}
	}
	return sub
}

// emptyFS 空文件系统：无 SPA 产物时的占位实现（任何读取都返回不存在）。
type emptyFS struct{}

// Open 实现 fs.FS：始终返回「文件不存在」。
func (emptyFS) Open(string) (fs.File, error) { return nil, fs.ErrNotExist }
