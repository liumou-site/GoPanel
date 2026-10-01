// store_path.go 应用落盘路径换算。
//
// 安装记录里的 WorkDir / EnvFile 落库时是**相对路径**（`data/store/<repo>/<ident>`，
// 相对面板进程工作目录），文件管理跳转 / 目录判断都需要绝对路径，这里统一换算。
package service

import (
	"path/filepath"
	"strings"
)

// absStorePath 把商店侧的落盘路径换算为绝对路径（已是绝对路径时原样返回）
func absStorePath(p string) string {
	p = strings.TrimSpace(p)
	if p == `` {
		return ``
	}
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return abs
}
