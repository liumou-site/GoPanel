// Package util 面板通用工具函数。
package util

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var (
	panelWorkDirOnce     sync.Once
	panelWorkDir         string
	panelWorkDirOverride string
)

// SetPanelWorkDir 显式设置面板工作目录（安装目录）：启动期从配置 install_dir
// 注入；传空串恢复按进程当前工作目录解析（开发态 / 无配置文件形态）。
// 必须在首次调用 PanelWorkDir 之前设置（进程启动阶段即完成）。
func SetPanelWorkDir(dir string) {
	panelWorkDirOnce = sync.Once{}
	panelWorkDirOverride = strings.TrimSpace(dir)
}

// PanelWorkDir 返回面板工作目录（安装目录）的绝对路径。
// 优先取启动期注入的 install_dir；未注入时沿用进程当前工作目录
// （systemd 的 WorkingDirectory 指向安装目录，开发态即源码根目录）；
// 解析失败回退当前目录原值。判定「面板管理的资产」（如商店应用编排目录）时使用。
func PanelWorkDir() string {
	panelWorkDirOnce.Do(func() {
		if strings.Compare(panelWorkDirOverride, "") != 0 {
			panelWorkDir = filepath.Clean(panelWorkDirOverride)
			return
		}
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
