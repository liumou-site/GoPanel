// config.go 升级模块的运行参数（全部可用环境变量覆盖）。
package upgrade

import (
	"os"
	"runtime"
	"strings"
)

// 环境变量名称（统一 GOPANEL_ 前缀，见 application/env.go 的命名约定）
const (
	envRepoSlug     = `GOPANEL_UPGRADE_REPO`
	envWebHost      = `GOPANEL_UPGRADE_WEB_HOST`
	envAPIHost      = `GOPANEL_UPGRADE_API_HOST`
	envToken        = `GOPANEL_UPGRADE_TOKEN`
	envProxy        = `GOPANEL_UPGRADE_PROXY`
	envDisabled     = `GOPANEL_UPGRADE_DISABLED`
	envDownloadBase = `GOPANEL_UPGRADE_DOWNLOAD_BASE`
	// envChannel 默认更新通道（stable / dev），面板内切换后的选择持久化于配置目录并优先于此处
	envChannel = `GOPANEL_UPGRADE_CHANNEL`
	// envVersion 覆盖版本号（默认取启动时经 bootstrap.Apply 注入的构建期版本，见 SetBuildInfo）
	envVersion = `GOPANEL_VERSION`
	// envBuildDate 覆盖构建日期（开发通道按发布时间判断新构建的基准）
	envBuildDate = `GOPANEL_BUILD_DATE`
)

// buildInfo 构建期信息（由 internal/bootstrap 在启动最早期通过 SetBuildInfo 注入，
// 构建期版本号由 ldflags -X 写入 internal/bootstrap.Build，见 Dockerfile.backend）
type buildInfo struct {
	version   string // 版本号（本地/调试构建为 dev，发布时被 ldflags 覆盖为 tag 名）
	pkg       string // 发行包标识（free / pro）
	buildDate string // 构建日期（RFC3339 或 YYYY-MM-DD），开发通道按时间判断用
}

// build 构建期信息（默认为本地开发形态）
var build = buildInfo{version: `dev`, pkg: `free`}

// SetBuildInfo 注入构建期版本号、发行包标识与构建日期（由 internal/bootstrap 调用）
func SetBuildInfo(version, pkg, buildDate string) {
	if v := Normalize(version); v != `` {
		build.version = v
	}
	if p := strings.ToLower(strings.TrimSpace(pkg)); p != `` {
		build.pkg = p
	}
	if d := strings.TrimSpace(buildDate); d != `` {
		build.buildDate = d
	}
}

// 内置默认值
const (
	defaultRepoSlug = `liumou_site/GoPanel`
	defaultWebHost  = `https://cnb.cool`
	defaultAPIHost  = `https://api.cnb.cool`
)

// Config 升级模块配置
type Config struct {
	RepoSlug     string // 仓库标识（组织/仓库）
	WebHost      string // 站点地址
	APIHost      string // 开放接口地址
	Token        string // CNB 访问令牌（可为空；私有仓库检测必须配置，公开仓库无需）
	Proxy        string // 下载代理前缀，如 https://gh-proxy.com（留空表示直连）
	Disabled     bool   // 通过 GOPANEL_UPGRADE_DISABLED=on 关闭更新检查
	DownloadBase string // 覆盖附件下载地址前缀（私有制品库/镜像站场景）
	Current      string // 当前版本号
	GOOS         string // 运行平台（用于决定更新方式）
	GOARCH       string // 运行架构（用于拼接附件名）
	// BuildDate 当前运行版本的构建日期（开发通道按发布时间判断新构建的基准，
	// 取不到时为空串，届时明确提示「无法判断」）
	BuildDate string
}

// LoadConfig 从环境变量装载配置（未设置项使用内置默认值）
func LoadConfig() Config {
	return Config{
		RepoSlug:     envDefault(envRepoSlug, defaultRepoSlug),
		WebHost:      strings.TrimRight(envDefault(envWebHost, defaultWebHost), `/`),
		APIHost:      strings.TrimRight(envDefault(envAPIHost, defaultAPIHost), `/`),
		Token:        strings.TrimSpace(os.Getenv(envToken)),
		Proxy:        strings.TrimRight(strings.TrimSpace(os.Getenv(envProxy)), `/`),
		Disabled:     isEnabled(os.Getenv(envDisabled)),
		DownloadBase: strings.TrimRight(strings.TrimSpace(os.Getenv(envDownloadBase)), `/`),
		Current:      currentVersion(),
		BuildDate:    currentBuildDate(),
		GOOS:         runtime.GOOS,
		GOARCH:       runtime.GOARCH,
	}
}

// Endpoints 返回版本检测所需的地址集合
func (c Config) Endpoints() Endpoints {
	return Endpoints{RepoSlug: c.RepoSlug, WebHost: c.WebHost, APIHost: c.APIHost}
}

// currentVersion 当前版本号：优先环境变量 GOPANEL_VERSION（容器/编排可覆盖），
// 其次构建期注入的版本号（发布流水线用 ldflags 写入 tag 名，见 internal/bootstrap）
func currentVersion() string {
	if v := strings.TrimSpace(os.Getenv(envVersion)); v != `` {
		return Normalize(v)
	}
	return Normalize(build.version)
}

// currentBuildDate 当前运行版本的构建日期：优先环境变量 GOPANEL_BUILD_DATE，
// 其次 bootstrap 注入的构建日期（含从 BuildTime 取日期部分的回退）
func currentBuildDate() string {
	if v := strings.TrimSpace(os.Getenv(envBuildDate)); v != `` {
		return v
	}
	return strings.TrimSpace(build.buildDate)
}

// envDefault 读取环境变量，未设置时返回默认值
func envDefault(key, defaults string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != `` {
		return value
	}
	return defaults
}

// isEnabled 解析开关型环境变量的真值
func isEnabled(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case `1`, `t`, `true`, `y`, `yes`, `on`, `enable`, `enabled`:
		return true
	}
	return false
}
