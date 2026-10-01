// Package frontend 嵌入管理端 SPA（Vite/React）构建产物。
//
// 选在本目录的理由：go:embed 只能嵌入**本包目录及其子目录**，不允许 `..`，
// 而 vite 的输出固定落在 frontend/management/dist。把 embed 指令写在这个包，
// 就用 `management/dist` 一条相对路径直接嵌入，**不需要任何中间复制**：
//
//	frontend/
//	├── embed.go            ← 本文件：//go:embed all:management/dist
//	└── management/dist/    ← npm run build 的原始输出（不入库，见 .gitignore）
//
// 本包只做「嵌入 + 暴露只读文件系统」，HTTP 处理见 internal/handler/frontend
// （它依赖 gin，本包不引任何 HTTP 框架，因此入口可安全导入它而不构成 import cycle）。
//
// 两个入口（仓库根 main.go 与 cmd/gopanel/main.go）都调用 Assets() 再把结果注入
// 服务器（server.New(cfg, server.WithAssets(assets))），SPA 内容随二进制分发：
//
//	go build -o GoPanel .              # 仓库根
//	go build -o GoPanel ./cmd/gopanel  # 子目录
//
// 干净检出下 management/dist 不存在，本文件提供 start 兜底（见 gitignore 说明）。
package frontend

import (
	"embed"
	"io/fs"
)

// distFS 嵌入管理端 SPA 构建产物（本包 management/dist）。
//
// 用 all: 前缀把 dist 下的隐藏文件（如 .vite/）一并嵌入。
//
//go:embed all:management/dist
var distFS embed.FS

// assetsRoot 嵌入 FS 内 SPA 产物所在的目录（与磁盘上的相对路径一致）。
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
