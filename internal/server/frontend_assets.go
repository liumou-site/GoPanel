// frontend_assets.go SPA 资源注入：函数式选项 + 磁盘/嵌入分层文件系统。
//
// 拆出独立文件有两个原因：
//   - server.go 已接近单文件行数上限（tool/checkline），装配细节放这里更清楚；
//   - SPA 资源的来源与优先级是一组自洽的规则，集中在一处便于核对。
package server

import (
	"io/fs"
	"os"
	"strings"
)

// Option 装配选项（函数式选项，避免 New 的参数列表随挂接项增长而失控）。
type Option func(*Server)

// applyOptions 依次应用装配选项（nil 选项跳过，便于调用方条件传参）。
func applyOptions(s *Server, opts []Option) {
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
}

// WithAssets 注入 SPA 资源文件系统（通常是 frontend.Assets() 的嵌入产物）。
//
// nil 时忽略，保持 Server.Assets 原值；传入空实现则前端路由退化为 404。
func WithAssets(assets fs.FS) Option {
	return func(s *Server) {
		if assets != nil {
			s.Assets = assets
		}
	}
}

// WithAssetsDir 以目录作为 SPA 资源（本地源码运行、产物已生成在磁盘时使用）。
//
// 仅在入口注入嵌入 FS 之外再叠加磁盘目录：磁盘有实际产物时优先读它，
// 因此「改完前端 → 重新 build → 重启」无需重新编译后端。
// 目录不存在时静默跳过（vite 未构建的干净检出属正常情形）。
func WithAssetsDir(dir string) Option {
	return func(s *Server) {
		if strings.Compare(dir, "") == 0 {
			return
		}
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			return
		}
		s.Assets = fs.FS(layeredFS{dir: os.DirFS(dir), base: s.Assets})
	}
}

// layeredFS 磁盘优先、嵌入兜底的 SPA 资源文件系统。
//
// 本地源码运行时磁盘上往往是刚构建的新产物，优先读它可省一次重编译；
// 容器/分发场景磁盘没有产物，直接命中嵌入 FS，实现与行为都只此一条路径。
type layeredFS struct {
	dir  fs.FS // 磁盘目录（os.DirFS，可为 nil）
	base fs.FS // 嵌入产物（go:embed）
}

// Open 实现 fs.FS：磁盘优先，缺失或出错回退嵌入内容。
func (l layeredFS) Open(name string) (fs.File, error) {
	if l.dir != nil {
		if f, err := l.dir.Open(name); err == nil {
			return f, nil
		}
	}
	if l.base == nil {
		return nil, fs.ErrNotExist
	}
	return l.base.Open(name)
}
