// Package bootstrap 在服务启动最早期注入构建期信息。
//
// 存在意义：构建期版本号（ldflags -X）与运行期环境变量分属两处，
// 而「检查更新」「程序信息」等模块需要在读取配置之前就拿到它们。
// 本包只做「读构建期变量 / 环境变量 → 交给消费者」的转发，不持有业务状态。
package bootstrap

import (
	"os"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/service/upgrade"
)

// Info 构建期注入的信息（由构建脚本通过 ldflags -X 写入）。
// 必须是变量（不能是常量）才能被 -X 覆盖；包路径为
// cnb.cool/liumou178/GoPanel/internal/bootstrap.build。
type Info struct {
	Version   string // 版本号（tag 名或分支名）
	Commit    string // 提交哈希
	BuildTime string // 构建时间（RFC3339）
	BuildDate string // 构建日期（RFC3339 或 YYYY-MM-DD），开发通道按时间判断新构建用
	Package   string // 发行包标识 free / pro
	Channel   string // 版本类型（更新通道）：dev 开发版 / stable 稳定版，构建流水线注入
}

// build 构建期信息。版本号默认取 gvt 版本集合管理的值（.gvt/version/backend.toml
// 指向本文件的 Version 字段，由 gvt bump 提升、gvt release 打 tag 发布）。
//
// ⚠️ 本结构体**只作为默认值与版本集合的锚点**，不是 ldflags 的注入目标：
// `-X` 只能改写包级**字符串变量**，`-X pkg.Struct.Field=…` 会被 go 静默忽略
// （曾按 Build.BuildTime 写过，实际从未生效，运行时一直靠 GOPANEL_* 环境变量兜底）。
// 真正的注入目标是下面的 buildVersion / buildCommit / buildTime / buildDate /
// buildPackage 包级变量。
var build = Info{
	Version:   "0.14.23",
	Commit:    "unknown",
	BuildTime: "unknown",
	BuildDate: "unknown",
	Package:   "free",
	Channel:   "stable",
}

// 构建期注入目标（ldflags -X 写入）。
// ⚠️ 必须是包级字符串变量且**以字符串字面量初始化** —— go 的 -X 只会改写
// 「字面量初始化的字符串变量」，写成 `buildVersion = build.Version` 一样会被忽略。
// 因此默认值写死在此，与上面的 build 结构体保持一致（build 仍是 gvt 锚点）。
var (
	buildVersion = "0.14.23"
	buildCommit  = "unknown"
	buildTime    = "unknown"
	buildDate    = "unknown"
	buildPackage = "free"
	buildChannel = "stable"
)

// defaults 编译期引用 build 结构体，确保 gvt 版本锚点不会被当作死代码移除；
// 同时约定「注入变量默认值 == build 结构体字段值」这一不变量（由单测守卫）。
var defaults = build //nolint:unused // gvt 版本锚点的编译期引用，防止链接器裁剪（单测守卫该不变量）

// 环境变量：构建期信息可在运行期被显式覆盖（环境按需调整）
const (
	// EnvVersion 覆盖版本号（同时是 -version 的真值开关，见 config.EnvVersion）
	EnvVersion = "GOPANEL_VERSION"
	// EnvCommit 覆盖提交哈希
	EnvCommit = "GOPANEL_COMMIT"
	// EnvBuildTime 覆盖构建时间
	EnvBuildTime = "GOPANEL_BUILD_TIME"
	// EnvBuildDate 覆盖构建日期（开发通道按发布时间判断新构建的基准）
	EnvBuildDate = "GOPANEL_BUILD_DATE"
	// EnvPackage 覆盖发行包标识 free / pro
	EnvPackage = "GOPANEL_PACKAGE"
)

// Apply 把构建期信息注入消费者（当前为 upgrade 模块）。
// 环境变量优先于构建期注入值，便于不重新编译即可调整显示版本。
func Apply() {
	upgrade.SetBuildInfo(upgrade.BuildMeta{
		Version:     Version(),
		BaseVersion: BaseVersion(),
		Package:     Package(),
		BuildDate:   BuildDate(),
		Channel:     Channel(),
		Commit:      Commit(),
	})
}

// BaseVersion gvt 版本集合锚点维护的实际版本号（build.Version，随代码版本
// 提升而变化，不受 ldflags / 环境变量注入影响）。开发构建展示用：
// 注入的版本号是分支名或 dev，锚点才是代码的真实版本（如 0.11.0）。
func BaseVersion() string {
	return build.Version
}

// DisplayVersion 返回展示/上报用实际版本号：构建期注入的分支名或 dev
// 回退到 gvt 版本锚点维护的实际版本号；稳定版 tag 保持原值。
func DisplayVersion() string {
	return upgrade.DisplayVersion(Version(), BaseVersion(), Channel())
}

// Snapshot 返回构建期信息快照（供自检日志与程序信息使用）。
func Snapshot() Info {
	return Info{
		Version:   Version(),
		Commit:    Commit(),
		BuildTime: BuildTime(),
		BuildDate: BuildDate(),
		Package:   Package(),
		Channel:   Channel(),
	}
}

// Channel 构建期注入的版本类型（更新通道）：dev 开发版 / stable 稳定版。
// 由构建流水线注入（dev 线 dev、tag 发布线 stable），本地构建默认 stable。
// 非法 / 空值回退稳定通道，保证消费方拿到合法通道。
func Channel() string {
	if channel := upgrade.NormalizeChannel(buildChannel); strings.Compare(channel, "") != 0 {
		return channel
	}
	return upgrade.DefaultChannel
}

// Version 当前版本号（环境变量 > 构建期注入）
func Version() string {
	if value := strings.TrimSpace(os.Getenv(EnvVersion)); strings.Compare(value, "") != 0 {
		return value
	}
	return buildVersion
}

// Commit 当前提交哈希（环境变量 > 构建期注入）
func Commit() string {
	if value := strings.TrimSpace(os.Getenv(EnvCommit)); strings.Compare(value, "") != 0 {
		return value
	}
	return buildCommit
}

// BuildTime 构建时间（环境变量 > 构建期注入）
func BuildTime() string {
	if value := strings.TrimSpace(os.Getenv(EnvBuildTime)); strings.Compare(value, "") != 0 {
		return value
	}
	return buildTime
}

// BuildDate 构建日期（环境变量 > 构建期注入 > 从 BuildTime 取日期部分）。
//
// 三级回退让「未注入 BuildDate 的老构建」也能参与开发通道的时间比较：
// 本次改动之前的二进制没有该字段，只能从已有的 BuildTime 里取日期部分。
func BuildDate() string {
	if value := strings.TrimSpace(os.Getenv(EnvBuildDate)); strings.Compare(value, "") != 0 && strings.Compare(value, "unknown") != 0 {
		return value
	}
	if value := strings.TrimSpace(buildDate); strings.Compare(value, "") != 0 && strings.Compare(value, "unknown") != 0 {
		return value
	}
	return dateOf(BuildTime())
}

// dateOf 取时间字符串的日期部分（YYYY-MM-DD）；无法识别时原样返回
func dateOf(value string) string {
	value = strings.TrimSpace(value)
	if len(value) >= len("2006-01-02") {
		return value[:len("2006-01-02")]
	}
	return value
}

// Package 发行包标识（环境变量 > 构建期注入 > free）
func Package() string {
	if value := strings.TrimSpace(os.Getenv(EnvPackage)); strings.Compare(value, "") != 0 {
		return value
	}
	return buildPackage
}
