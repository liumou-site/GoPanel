// root.go 文件管理根目录解析：决定文件管理器可见的「边界」。
//
// 优先级（高 → 低）：
//  1. 环境变量 GOPANEL_FILE_MANAGER_ROOT（运行期显式指定，用于隔离测试等场景）
//  2. 配置文件 [filemanager] root（启动时经 Configure 注入）
//  3. 缺省根目录 = GoPanel 配置目录（config.toml 所在目录，启动时经 Configure 注入）：
//     文件管理默认只能访问面板自身配置目录，不能越界访问其他路径
//  4. 全部缺省时回退当前工作目录（单元测试形态）
//
// 解析出的根目录是**边界**，所有请求路径都必须落在其下（见 Service.Resolve
// 与 guard.go 的符号链接二次校验）。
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
	rootOnce       sync.Once
	rootPath       string
	configuredRoot string // 配置文件 [filemanager] root（启动时注入，可为空）
	fallbackRoot   string // 缺省根目录（gopanel 配置目录，启动时注入，可为空）
)

// Configure 注入配置文件来源的根目录（启动时调用一次，随后 ResetRoot 使其生效）。
func Configure(explicit, fallback string) {
	configuredRoot = strings.TrimSpace(explicit)
	fallbackRoot = strings.TrimSpace(fallback)
	ResetRoot()
}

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

// detectRoot 按优先级解析根目录，返回绝对路径。
func detectRoot() string {
	if custom := strings.TrimSpace(os.Getenv(EnvRoot)); custom != `` {
		return absOf(custom)
	}
	if configuredRoot != `` {
		return absOf(configuredRoot)
	}
	if fallbackRoot != `` {
		return absOf(fallbackRoot)
	}
	return absOf(`.`)
}

// absOf 转为绝对路径（失败时原样返回，避免把可用路径变成空串）。
func absOf(p string) string {
	abs, err := filepath.Abs(filepath.FromSlash(p))
	if err != nil {
		return p
	}
	return abs
}
