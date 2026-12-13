// root.go 文件管理根目录解析：决定文件管理器可见的「边界」。
//
// 优先级（高 → 低）：
//  1. 环境变量 GOPANEL_FILE_MANAGER_ROOT（运行期显式指定，用于隔离测试等场景）
//  2. 配置文件 [filemanager] root（启动时经 Configure 注入；系统级安装的
//     nginx / Caddy 等中间件配置目录如 /etc/caddy 可在此显式放开）
//  3. 面板安装目录下的 data/store（应用商店安装持久化目录）：文件管理默认
//     只展示已安装应用与商店数据；面板自身配置、证书、数据库等运行期数据
//     不再默认暴露。应用市场「跳转文件管理」依赖该边界
//
// 解析出的根目录是**边界**，所有请求路径都必须落在其下；附加白名单目录
// （ExtraRoots，如商店应用安装持久化目录）不受主根配置影响、始终可访问
// （见 Service.Resolve 与 guard.go 的符号链接二次校验）。进程内解析一次后缓存。
package file

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// 根目录解析相关的环境变量。
const (
	// EnvRoot 显式指定文件管理根目录（优先级最高）。
	EnvRoot = `GOPANEL_FILE_MANAGER_ROOT`
)

var (
	rootOnce       sync.Once
	rootPath       string
	configuredRoot string   // 配置文件 [filemanager] root（启动时注入，可为空）
	extraRoots     []string // 附加白名单目录（启动时注入；不受主根配置影响）
)

// Configure 注入配置文件来源的根目录（启动时调用一次，随后 ResetRoot 使其生效）。
func Configure(explicit string) {
	configuredRoot = strings.TrimSpace(explicit)
	ResetRoot()
}

// SetExtraRoots 注入附加白名单目录（启动时调用一次）：无论主根如何配置，
// 这些目录始终可访问——商店应用安装持久化目录等面板资产不应因管理员
// 收窄主根而失联。空串与重复项忽略，路径规范化为绝对形态。
func SetExtraRoots(roots ...string) {
	normalized := make([]string, 0, len(roots))
	seen := map[string]bool{Root(): true}
	for _, r := range roots {
		r = strings.TrimSpace(r)
		if strings.Compare(r, ``) == 0 {
			continue
		}
		r = absOf(r)
		if seen[r] {
			continue
		}
		seen[r] = true
		normalized = append(normalized, r)
	}
	extraRoots = normalized
	ResetRoot()
}

// ExtraRoots 返回附加白名单目录（副本；调用方可安全修改）。
func ExtraRoots() []string {
	return append([]string(nil), extraRoots...)
}

// Roots 返回全部白名单目录（主根在前，附加目录在后；前端展示与切换用）。
func Roots() []string {
	return append([]string{Root()}, ExtraRoots()...)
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
	if custom := strings.TrimSpace(os.Getenv(EnvRoot)); strings.Compare(custom, ``) != 0 {
		return absOf(custom)
	}
	if strings.Compare(configuredRoot, ``) != 0 {
		return absOf(configuredRoot)
	}
	// 缺省 = 安装目录下的 data/store：文件管理只暴露应用商店落盘目录，
	// 不把面板配置、证书、数据库等运行期数据暴露在文件管理顶部。
	return absOf(filepath.Join(util.PanelWorkDir(), `data`, `store`))
}

// absOf 转为绝对路径（失败时原样返回，避免把可用路径变成空串）。
func absOf(p string) string {
	abs, err := filepath.Abs(filepath.FromSlash(p))
	if err != nil {
		return p
	}
	return abs
}
