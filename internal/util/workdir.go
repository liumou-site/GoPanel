// Package util 面板通用工具函数。
package util

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var (
	panelWorkDirOnce sync.Once
	panelWorkDir     string
)

// PanelWorkDir 返回面板工作目录（安装目录）的绝对路径。
// systemd 服务单元的 WorkingDirectory 指向安装目录，二进制宿主机安装 /
// 开发态均以进程工作目录为准；解析失败回退当前目录原值。
// 判定「面板管理的资产」（如商店应用编排目录）时使用。
func PanelWorkDir() string {
	panelWorkDirOnce.Do(func() {
		dir, err := os.Getwd()
		if err != nil {
			panelWorkDir = `.`
			return
		}
		panelWorkDir = filepath.Clean(dir)
	})
	return panelWorkDir
}

// WithinPanelWorkDir 判断路径是否位于面板工作目录之内（含等于）。
// 空路径与相对路径一律返回 false；用于删除类操作的边界强制校验。
func WithinPanelWorkDir(path string) bool {
	path = strings.TrimSpace(path)
	if strings.Compare(path, ``) == 0 {
		return false
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	abs = filepath.Clean(abs)
	root := PanelWorkDir()
	if strings.Compare(abs, root) == 0 {
		return true
	}
	return strings.HasPrefix(abs, root+string(filepath.Separator))
}
