// Package statistics 嵌入统计站 SPA 产物（frontend/statistics/dist）。
//
// 统计端自 2026-11-17 起是独立二进制（cmd/statistics），因此统计站页面
// 由本包单独持有 //go:embed：面板二进制不再携带统计站资源，统计端也不
// 携带管理端资源，两个入口各自只装自己需要的东西。
//
// 说明：go:embed 只能嵌入本包目录及其子目录，所以文件必须放在 frontend/statistics/
// 下（与 vite 的 dist 输出同目录）；本包不依赖任何 HTTP 框架，入口可安全导入。
package statistics

import (
	"embed"
	"io/fs"
)

// distFS 统计站构建产物（all: 前缀把隐藏文件一并嵌入）。
//
//go:embed all:dist
var distFS embed.FS

// Assets 返回统计站 SPA 产物文件系统（相对 dist 根目录，可直接交给文件服务）。
//
// 干净检出（dist 只有 .gitkeep）或前端未构建时返回空文件系统：
// 统计端仍可启动并只提供 /api/statistics/* 接口，页面路径返回 404，不会 panic。
func Assets() fs.FS {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		return emptyFS{}
	}
	return sub
}

// emptyFS 空文件系统：产物缺失时的占位实现。
type emptyFS struct{}

// Open 实现 fs.FS：始终返回「文件不存在」。
func (emptyFS) Open(string) (fs.File, error) { return nil, fs.ErrNotExist }
