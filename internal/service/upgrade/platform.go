// platform.go 运行平台相关的辅助逻辑：
// 可执行文件路径、容器判定、配置目录、发布附件命名规则。
package upgrade

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// 发布附件命名（与 scripts/cnb/build-binaries.sh、scripts/install.sh 保持一致）：
//
//	darwin / windows 为本地开发构建，附件名沿用同一规则但通常没有对应附件
const (
	assetPrefix = `GoPanel-`
	// 32 位 arm 以软浮点方式编译，文件名带 -softfloat 后缀（见 build-binaries.sh）
	softfloatSuffix = `-softfloat`
	// packageSuffix 发布附件后缀：自 v5.x 起先压缩再上传（ISSUE #238），
	// Release 附件一律是 .tar.gz，包内为同名裸二进制
	packageSuffix = `.tar.gz`
)

// BinaryName 返回指定平台/架构的**裸二进制**名（= 压缩包内文件名）
func BinaryName(goos, goarch string) string {
	switch goarch {
	case `arm`:
		return assetPrefix + goos + `-arm` + softfloatSuffix
	default:
		return assetPrefix + goos + `-` + goarch
	}
}

// AssetName 返回指定平台/架构的发布附件名（Release 附件 = 压缩包，
// 面板在线升级下载与 install.sh 拿到的都是该名称）
func AssetName(goos, goarch string) string {
	return BinaryName(goos, goarch) + packageSuffix
}

// binariesReleased 该平台/架构是否有二进制发布（仅 Linux 三个架构）
func binariesReleased(goos, goarch string) bool {
	if goos != `linux` {
		// 本地开发（darwin/windows）没有发布附件，只能走手动更新
		return goos == `windows`
	}
	switch goarch {
	case `amd64`, `arm64`, `arm`:
		return true
	}
	return false
}

// initExecutablePath 程序路径缓存（包初始化时解析一次）。
// 升级替换是 rename：旧二进制 inode 被改名为 .bak 后 /proc/self/exe 会跟随
// inode 指向备份文件，替换后再解析 os.Executable() 得到的是备份路径；
// 因此必须在进程启动最早期（任何替换发生之前）解析并缓存。
var initExecutablePath = resolveExecutablePath()

// resolveExecutablePath 解析当前进程的可执行文件绝对路径（解析软链接，失败时返回空串）
func resolveExecutablePath() string {
	exe, err := os.Executable()
	if err != nil {
		return ``
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		return resolved
	}
	return exe
}

// ExecutablePath 当前进程的可执行文件绝对路径（启动时缓存，替换前后一致；失败时返回空串）
func ExecutablePath() string {
	if executablePathHook != nil {
		return executablePathHook()
	}
	return initExecutablePath
}

// executablePathHook 程序路径注入点（测试用；生产为 nil）
var executablePathHook func() string

// defaultConfigDir 面板配置目录默认值（包级变量供单测注入不可创建路径）
var defaultConfigDir = `/etc/gopanel`

// ConfigDir 面板配置目录：升级通道选择与被忽略版本清单的存放位置。
// 优先环境变量 GOPANEL_CONF_DIR；默认固定在系统配置目录 /etc/gopanel
// （与缺省配置文件 config.toml 同目录），目录不存在就地创建（含父目录）。
//
// 刻意不回退相对路径 config/：回退会让状态文件落点随工作目录漂移
// （换目录执行就读不回，表现为通道选择 / 忽略清单「丢失」）。
// 目录创建失败时仍返回 /etc/gopanel，由后续写操作显式报错，问题可见；
// 之前「存在才用，否则回退 config/」的口径已废弃。
func ConfigDir() string {
	if value := strings.TrimSpace(os.Getenv(`GOPANEL_CONF_DIR`)); value != `` {
		return value
	}
	_ = os.MkdirAll(defaultConfigDir, 0o755)
	return defaultConfigDir
}

// goVersion 运行时 Go 版本
func goVersion() string { return runtime.Version() }

// builtVersion 构建期注入的版本号（测试与日志用）
func builtVersion() string { return build.version }
