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
	// envInterval 自动检查更新的周期（Go duration 如 30m / 6h，缺省 6h；0 / off 关闭）
	envInterval = `GOPANEL_UPGRADE_INTERVAL`
	// envVersion 覆盖版本号（默认取启动时经 bootstrap.Apply 注入的构建期版本，见 SetBuildInfo）
	envVersion = `GOPANEL_VERSION`
	// envBuildDate 覆盖构建日期（开发通道按发布时间判断新构建的基准）
	envBuildDate = `GOPANEL_BUILD_DATE`
)

// buildInfo 构建期信息（由 internal/bootstrap 在启动最早期通过 SetBuildInfo 注入，
// 构建期版本号由构建脚本 ldflags -X 写入 internal/bootstrap.Build）
type buildInfo struct {
	version string // 版本号（本地/调试构建为 dev，发布时被 ldflags 覆盖为 tag 名）
	// baseVersion gvt 版本集合锚点维护的实际版本号（不受 ldflags / 环境变量注入
	// 影响，随代码版本提升而变化）；开发构建的版本号展示用
	baseVersion string
	pkg         string // 发行包标识（free / pro）
	// buildDate 构建日期（RFC3339 或 YYYY-MM-DD），开发通道按时间判断用
	buildDate string
	// channel 版本类型（更新通道）：dev 构建默认跟开发通道，tag 构建默认稳定通道
	channel string
	// commit 构建提交哈希：dev 通道版本号恒为 dev，提交 + 构建时间才是区分构建的键
	commit string
}

// build 构建期信息（默认为本地开发形态）
var build = buildInfo{version: `dev`, pkg: `free`, channel: ChannelStable}

// BuildMeta 构建期标识集合（SetBuildInfo 的入参，由 internal/bootstrap 组装）
type BuildMeta struct {
	Version string // 版本号（tag 名；dev 通道恒为 dev）
	// BaseVersion gvt 版本集合锚点维护的实际版本号（如 0.10.1）；
	// 开发构建的版本号展示用（注入版本是分支名，不具版本语义）
	BaseVersion string
	Package     string // 发行包标识 free / pro
	BuildDate   string // 构建日期（RFC3339 或 YYYY-MM-DD）
	Channel     string // 版本类型（更新通道）dev / stable
	Commit      string // 构建提交哈希（unknown 视为未注入）
}

// SetBuildInfo 注入构建期标识（由 internal/bootstrap 在启动最早期调用；
// 空值 / unknown 不覆盖默认值）
func SetBuildInfo(meta BuildMeta) {
	if v := Normalize(meta.Version); strings.Compare(v, ``) != 0 {
		build.version = v
	}
	if v := strings.TrimSpace(meta.BaseVersion); strings.Compare(v, ``) != 0 {
		build.baseVersion = v
	}
	if p := strings.ToLower(strings.TrimSpace(meta.Package)); strings.Compare(p, ``) != 0 {
		build.pkg = p
	}
	if d := strings.TrimSpace(meta.BuildDate); strings.Compare(d, ``) != 0 {
		build.buildDate = d
	}
	if c := NormalizeChannel(meta.Channel); strings.Compare(c, ``) != 0 {
		build.channel = c
	}
	if c := strings.TrimSpace(meta.Commit); strings.Compare(c, ``) != 0 && strings.Compare(c, `unknown`) != 0 {
		build.commit = c
	}
}

// 内置默认值
const (
	defaultRepoSlug = `liumou178/GoPanel`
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
	// BaseVersion gvt 版本集合锚点维护的实际版本号（未注入为空串）
	BaseVersion string
	GOOS        string // 运行平台（用于决定更新方式）
	GOARCH      string // 运行架构（用于拼接附件名）
	// BuildDate 当前运行版本的构建日期（开发通道按发布时间判断新构建的基准，
	// 取不到时为空串，届时明确提示「无法判断」）
	BuildDate string
	// BuildChannel 构建期注入的版本类型（dev / stable）：面板内置默认更新通道
	// 与构建形态一致（dev 构建默认跟开发通道），用户在面板内的切换优先于此处
	BuildChannel string
	// BuildCommit 构建提交哈希（dev 通道区分构建用，升级日志展示）
	BuildCommit string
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
		// BaseVersion gvt 版本集合锚点的实际版本号（开发构建展示用，可为空）
		BaseVersion:  build.baseVersion,
		BuildDate:    currentBuildDate(),
		BuildChannel: build.channel,
		BuildCommit:  build.commit,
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
	if v := strings.TrimSpace(os.Getenv(envVersion)); strings.Compare(v, ``) != 0 {
		return Normalize(v)
	}
	return Normalize(build.version)
}

// DisplayVersion 将构建期注入的当前版本号解析为展示/上报用版本号：
// 构建线注入的分支名（如 master / feature/x）或 dev 不具版本语义，
// 统一回退到 gvt 版本锚点维护的实际版本号（baseVersion）。
// 稳定版注入的版本 tag（带数字版本段）仍按原值展示。
func DisplayVersion(current, baseVersion, channel string) string {
	current = Normalize(current)
	base := Normalize(baseVersion)
	if strings.Compare(NormalizeChannel(channel), ChannelDev) == 0 {
		if strings.Compare(base, ``) != 0 {
			return base
		}
		return ChannelDev
	}
	if strings.Compare(leadingDigits(current), ``) == 0 && strings.Compare(base, ``) != 0 {
		return base
	}
	return current
}

// displayCurrentVersion 展示用当前版本号（口径与 DisplayVersion 一致）。
func displayCurrentVersion(cfg Config) string {
	return DisplayVersion(cfg.Current, cfg.BaseVersion, cfg.BuildChannel)
}

// currentBuildDate 当前运行版本的构建日期：优先环境变量 GOPANEL_BUILD_DATE，
// 其次 bootstrap 注入的构建日期（含从 BuildTime 取日期部分的回退）
func currentBuildDate() string {
	if v := strings.TrimSpace(os.Getenv(envBuildDate)); strings.Compare(v, ``) != 0 {
		return v
	}
	return strings.TrimSpace(build.buildDate)
}

// envDefault 读取环境变量，未设置时返回默认值
func envDefault(key, defaults string) string {
	if value := strings.TrimSpace(os.Getenv(key)); strings.Compare(value, ``) != 0 {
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
