package bootstrap

import (
	"regexp"
	"strings"
	"testing"
)

func TestVersionBuildsFromLdflagsOrEnv(t *testing.T) {
	// 默认（未注入 / 未设环境变量）取 gvt 版本集合管理的初始版本，
	// 发布构建时被 ldflags -X 覆盖为 tag 名
	t.Setenv(EnvVersion, "")
	t.Setenv(EnvCommit, "")
	t.Setenv(EnvBuildTime, "")
	t.Setenv(EnvPackage, "")
	if got := Version(); strings.Compare(got, "0.14.20") != 0 {
		t.Fatalf("默认版本 = %q, want 0.14.20", got)
	}
	if got := Package(); strings.Compare(got, "free") != 0 {
		t.Fatalf("默认发行包 = %q, want free", got)
	}

	// 环境变量优先于构建期注入值
	t.Setenv(EnvVersion, "v5.4.0")
	t.Setenv(EnvPackage, "pro")
	t.Setenv(EnvCommit, "abc1234")
	t.Setenv(EnvBuildTime, "2026-09-17T00:00:00Z")
	if got := Version(); strings.Compare(got, "v5.4.0") != 0 {
		t.Fatalf("环境变量未覆盖版本: %q", got)
	}
	if got := Package(); strings.Compare(got, "pro") != 0 {
		t.Fatalf("环境变量未覆盖发行包: %q", got)
	}
	if got := Commit(); strings.Compare(got, "abc1234") != 0 {
		t.Fatalf("未读取提交哈希: %q", got)
	}
	if got := BuildTime(); strings.Compare(got, "2026-09-17T00:00:00Z") != 0 {
		t.Fatalf("未读取构建时间: %q", got)
	}
}

// TestApplyAndSnapshot Apply 注入后快照应与环境变量一致。
func TestApplyAndSnapshot(t *testing.T) {
	t.Setenv(EnvVersion, "v9.9.9")
	t.Setenv(EnvPackage, "pro")
	Apply()

	info := Snapshot()
	if strings.Compare(info.Version, "v9.9.9") != 0 || strings.Compare(info.Package, "pro") != 0 {
		t.Fatalf("快照未反映最终构建信息: %+v", info)
	}
}

// 未注入 / 未设置环境变量时的兜底值：版本为 gvt 版本集合管理的初始版本、
// 提交与构建时间 unknown、发行包 free。
// 这些值会出现在「服务启动自检」日志里，兜底必须稳定，否则排障时无法区分
// 「构建期没注入」与「环境变量传错」。
func TestDefaultsWhenNothingInjected(t *testing.T) {
	for _, key := range []string{EnvVersion, EnvCommit, EnvBuildTime, EnvPackage} {
		t.Setenv(key, "")
	}
	t.Setenv("GOPANEL_DB_PASSWORD", "")
	if got := Version(); strings.Compare(got, "0.14.20") != 0 {
		t.Fatalf("默认版本 = %q, want 0.14.20", got)
	}
	if got := Commit(); strings.Compare(got, "unknown") != 0 {
		t.Fatalf("默认提交 = %q, want unknown", got)
	}
	if got := BuildTime(); strings.Compare(got, "unknown") != 0 {
		t.Fatalf("默认构建时间 = %q, want unknown", got)
	}
	if got := Package(); strings.Compare(got, "free") != 0 {
		t.Fatalf("默认发行包 = %q, want free", got)
	}
}

// 环境变量两侧空白需剔除：1Panel 变量面板粘贴时经常带上空格 / 换行
func TestEnvValuesAreTrimmed(t *testing.T) {
	t.Setenv(EnvVersion, "  v5.4.1\n")
	t.Setenv(EnvCommit, " abc1234 ")
	t.Setenv(EnvBuildTime, " 2026-09-17T00:00:00Z ")
	t.Setenv(EnvPackage, " pro ")
	if got := Version(); strings.Compare(got, "v5.4.1") != 0 {
		t.Fatalf("版本未去空白: %q", got)
	}
	if got := Commit(); strings.Compare(got, "abc1234") != 0 {
		t.Fatalf("提交未去空白: %q", got)
	}
	if got := BuildTime(); strings.Compare(got, "2026-09-17T00:00:00Z") != 0 {
		t.Fatalf("构建时间未去空白: %q", got)
	}
	if got := Package(); strings.Compare(got, "pro") != 0 {
		t.Fatalf("发行包未去空白: %q", got)
	}
}

// 与 config 的版本开关同源：GOPANEL_VERSION 同时是 -version 的真值开关与版本号来源。
func TestVersionEnvIsSharedWithConfigToggle(t *testing.T) {
	t.Setenv(EnvVersion, "1")
	if !envTruthy(Version()) {
		t.Fatalf("GOPANEL_VERSION=1 应被识别为真值开关，实际版本标记 %q", Version())
	}
	t.Setenv(EnvVersion, "v5.4.0")
	if envTruthy(Version()) {
		t.Fatal("GOPANEL_VERSION=v5.4.0 应作为版本号而非开关")
	}
}

// envTruthy 与 config.envBoolValue 保持同一套真值字面量（此处独立实现以便断言）。
func envTruthy(v string) bool {
	switch v {
	case "1", "true", "yes", "on", "y", "t", "Y", "T", "TRUE", "Yes", "On":
		return true
	}
	return false
}

// BuildDate 的三级回退：环境变量 > 构建期注入 > BuildTime 的日期部分。
// 开发通道按发布时间判断新构建时以它为基准，老构建（无 BuildDate）也能参与比较。
func TestBuildDateFallbacks(t *testing.T) {
	// 老构建场景：未注入 BuildDate，从 BuildTime 取日期部分
	t.Setenv(EnvBuildDate, "")
	t.Setenv(EnvBuildTime, "2026-09-30T07:19:46Z")
	if got := BuildDate(); strings.Compare(got, "2026-09-30") != 0 {
		t.Fatalf("应从 BuildTime 取日期部分 2026-09-30，实际 %q", got)
	}

	// 环境变量优先
	t.Setenv(EnvBuildDate, " 2026-10-01 ")
	if got := BuildDate(); strings.Compare(got, "2026-10-01") != 0 {
		t.Fatalf("环境变量应优先，实际 %q", got)
	}
}

// 注入变量的默认值必须与 build 结构体保持一致：build 是 gvt 版本集合的锚点，
// 注入变量才是 ldflags 的目标（-X 只能改写字面量初始化的包级字符串变量）。
func TestInjectedDefaultsMatchStruct(t *testing.T) {
	if strings.Compare(defaults.Version, buildVersion) != 0 || strings.Compare(defaults.Commit, buildCommit) != 0 ||
		strings.Compare(defaults.BuildTime, buildTime) != 0 || strings.Compare(defaults.BuildDate, buildDate) != 0 ||
		strings.Compare(defaults.Package, buildPackage) != 0 {
		t.Fatalf("注入变量默认值与 build 结构体不一致: %+v", defaults)
	}
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(buildVersion) {
		t.Fatalf("版本号默认值需为 x.y.z 形态（gvt 版本集合依赖），实际 %q", buildVersion)
	}
}

// DisplayVersion 上报/展示版本号：流水线注入的分支名（如 master）不能进入版本分布，
// 需按通道回退到 gvt 版本锚点的实际版本号；稳定版 tag 保持原值。
func TestDisplayVersionUsesActualVersion(t *testing.T) {
	oldChannel := buildChannel
	t.Cleanup(func() { buildChannel = oldChannel })
	base := build.Version

	buildChannel = "dev"
	t.Setenv(EnvVersion, "master")
	if got := DisplayVersion(); strings.Compare(got, base) != 0 {
		t.Fatalf("开发版分支名应回退实际版本 %q，实际 %q", base, got)
	}
	buildChannel = "stable"
	t.Setenv(EnvVersion, "master")
	if got := DisplayVersion(); strings.Compare(got, base) != 0 {
		t.Fatalf("稳定通道分支名应回退实际版本 %q，实际 %q", base, got)
	}
	t.Setenv(EnvVersion, "v0.12.20")
	if got := DisplayVersion(); strings.Compare(got, "0.12.20") != 0 {
		t.Fatalf("稳定版 tag 应保持原值（去 v）: %q", got)
	}
}
