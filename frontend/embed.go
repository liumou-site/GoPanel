// Package frontend 嵌入两套前端产物：管理端 SPA 与统计站 SPA。
//
// 选在本目录的理由：go:embed 只能嵌入**本包目录及其子目录**，不允许 `..`，
// 而两套 vite 产物分别落在 frontend/management/dist 与 frontend/statistics/dist。
// 把 embed 指令写在这个包，就用两条相对路径直接嵌入，**不需要任何中间复制**：
//
//	frontend/
//	├── embed.go              ← 本文件：//go:embed all:management/dist all:statistics/dist
//	├── management/dist/      ← 管理端 npm run build 的原始输出（不入库，见 .gitignore）
//	└── statistics/dist/      ← 统计站 npm run build 的原始输出（同上）
//
// 本包只做「嵌入 + 暴露只读文件系统」，HTTP 处理分别见
// internal/handler/frontend 与 internal/handler/statistics（都依赖 gin，
// 本包不引任何 HTTP 框架，因此入口可安全导入它而不构成 import cycle）。
//
// 仓库根 main.go 调用 Assets() / StatisticsAssets() 再把结果注入服务器：
//
//	go build -o GoPanel .              # 仓库根（唯一入口）
//
// 干净检出下两个 dist 目录都不存在，本文件提供空文件系统兜底（见 gitignore 说明）。
package frontend

import (
	"embed"
	"io/fs"
)

// distFS 嵌入两套前端产物（两处 dist 目录都用 all: 前缀，隐藏文件一并嵌入）。
//
//go:embed all:management/dist all:statistics/dist
var distFS embed.FS

// 产物在嵌入 FS 内的目录（与磁盘上的相对路径一致）。
const (
	assetsRoot     = "management/dist"
	statisticsRoot = "statistics/dist"
)

// Assets 返回管理端 SPA 产物文件系统（相对根目录，可直接交给 http.FileServer 使用）。
//
// 取不到 management/dist 时回退到空文件系统——SPA 尚未构建或无嵌入时，
// 路由仍可注册，只是所有前端路径返回 404，而不是启动即 panic。
func Assets() fs.FS { return subFS(assetsRoot) }

// StatisticsAssets 返回统计站 SPA 产物文件系统（统计端部署时由它提供公共统计页）。
//
// 与 Assets 同口径：产物缺失时返回空文件系统，服务照常启动（只是页面 404）。
func StatisticsAssets() fs.FS { return subFS(statisticsRoot) }

// subFS 取嵌入 FS 下的子目录；失败时回退空文件系统。
func subFS(dir string) fs.FS {
	sub, err := fs.Sub(distFS, dir)
	if err != nil {
		return emptyFS{}
	}
	return sub
}

// emptyFS 空文件系统：无 SPA 产物时的占位实现（任何读取都返回不存在）。
type emptyFS struct{}

// Open 实现 fs.FS：始终返回「文件不存在」。
func (emptyFS) Open(string) (fs.File, error) { return nil, fs.ErrNotExist }
