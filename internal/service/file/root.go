// root.go 文件管理根目录解析：决定文件管理器可见的「边界」。
//
// 运行形态（二进制宿主机安装）：根目录为 `/`（或在配置中收窄）；
// GOPANEL_FILE_MANAGER_ROOT 指定后优先，用于把面板限制在某一目录内。
//
// 解析出的根目录是**边界**，所有请求路径都必须落在其下（见 Service.Resolve）。
package file

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// 根目录解析相关的环境变量。
const (
	// EnvRoot 显式指定文件管理根目录（优先级最高）。
	EnvRoot = `GOPANEL_FILE_MANAGER_ROOT`
)

var (
	rootOnce sync.Once
	rootPath string
)

// Root 返回文件管理根目录（进程内解析一次后缓存）。
func Root() string {
	rootOnce.Do(func() {
		rootPath = detectRoot()
	})
	return rootPath
}

// ResetRoot 清除根目录缓存（测试与配置热更新使用）。
func ResetRoot() {
	rootOnce = sync.Once{}
	rootPath = ``
}

// detectRoot 按优先级解析根目录，返回绝对路径（解析失败回退当前工作目录）。
func detectRoot() string {
	if custom := strings.TrimSpace(os.Getenv(EnvRoot)); custom != `` {
		return absOf(custom)
	}
	// 二进制宿主机安装：文件管理面向本机根目录
	return absOf(`/`)
}

// absOf 转为绝对路径（失败时原样返回，避免把可用路径变成空串）。
func absOf(p string) string {
	abs, err := filepath.Abs(filepath.FromSlash(p))
	if err != nil {
		return p
	}
	return abs
}
