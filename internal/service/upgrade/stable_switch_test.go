package upgrade

import (
	"strings"
	"testing"
	"time"
)

// 开发版切换到稳定通道：最新稳定版发布时间早于当前构建时间时，不显示为新版本。

const stableTimedReleaseJSON = `[
  {"tag_name": "v5.5.0", "prerelease": false, "body": "正式版发布说明",
   "updated_at": "2026-11-16T01:02:03Z", "created_at": "2026-11-01T00:00:00Z"}
]`

// stableSwitchService 构造一个稳定通道、指定当前版本与构建时间的升级服务
func stableSwitchService(t *testing.T, host, version, buildDate string) *Service {
	t.Helper()
	t.Setenv(envChannel, ChannelStable)
	t.Setenv(envToken, ``)
	t.Setenv(envWebHost, host)
	t.Setenv(envAPIHost, `http://127.0.0.1:1`)
	t.Setenv(envVersion, version)
	t.Setenv(envBuildDate, buildDate)
	t.Setenv(envDisabled, ``)
	// 隔离配置目录，避免本机已保存的通道选择覆盖测试指定的稳定通道
	origDir := configDirFn
	dir := t.TempDir()
	configDirFn = func() string { return dir }
	t.Cleanup(func() { configDirFn = origDir })
	return &Service{}
}

// TestStableSwitchDevBuildNewerThanRelease 开发构建晚于稳定版发布时间 → 不算新版本
func TestStableSwitchDevBuildNewerThanRelease(t *testing.T) {
	srv := devReleaseServer(t, stableTimedReleaseJSON)
	// 稳定版发布于 2026-11-16，当前开发构建 2026-11-20，构建更新
	svc := stableSwitchService(t, srv.URL, `dev`, `2026-11-20T08:00:00Z`)

	info := svc.Check()
	if info.HasUpdate {
		t.Fatalf("稳定版发布时间早于当前构建时间时不应提示新版本，message=%q", info.Message)
	}
	if info.Ignored {
		t.Fatal("不应标记为已忽略")
	}
	if strings.Compare(info.LatestVersion, `5.5.0`) != 0 {
		t.Fatalf("仍应返回稳定通道最新版本 5.5.0，实际 %q", info.LatestVersion)
	}
	if info.LatestPublishedAt == 0 {
		t.Fatal("应保留稳定版发布时间")
	}
	if !strings.Contains(info.Message, "不视为新版本") {
		t.Fatalf("文案应说明不视为新版本，实际 %q", info.Message)
	}
}

// TestStableSwitchDevBuildOlderThanRelease 稳定版发布时间晚于开发构建 → 正常提示新版本
func TestStableSwitchDevBuildOlderThanRelease(t *testing.T) {
	srv := devReleaseServer(t, stableTimedReleaseJSON)
	// 当前开发构建 2026-11-10，早于稳定版发布 2026-11-16 → 应提示更新
	svc := stableSwitchService(t, srv.URL, `dev`, `2026-11-10T08:00:00Z`)

	info := svc.Check()
	if !info.HasUpdate {
		t.Fatalf("稳定版晚于当前构建时应提示新版本，message=%q", info.Message)
	}
	if !strings.Contains(info.Message, "发现新版本 v5.5.0") {
		t.Fatalf("应提示发现新版本，实际 %q", info.Message)
	}
}

// TestStableSwitchDevBuildSameDayDateOnly 只有日期粒度的构建：与稳定版同日视为同一构建
func TestStableSwitchDevBuildSameDayDateOnly(t *testing.T) {
	srv := devReleaseServer(t, stableTimedReleaseJSON)
	// 构建日期仅到天，与稳定版发布日同为 2026-11-16
	svc := stableSwitchService(t, srv.URL, `dev`, `2026-11-16`)

	info := svc.Check()
	if info.HasUpdate {
		t.Fatalf("同日构建不应提示新版本，message=%q", info.Message)
	}
	if !strings.Contains(info.Message, "不视为新版本") {
		t.Fatalf("文案应说明不视为新版本，实际 %q", info.Message)
	}
}

// TestStableSwitchMissingReleaseTimeFallsBack 发布时间缺失时无法按时间比较，回退版本号口径
func TestStableSwitchMissingReleaseTimeFallsBack(t *testing.T) {
	const noTimeJSON = `[{"tag_name": "v5.5.0", "prerelease": false, "body": "正式版"}]`
	srv := devReleaseServer(t, noTimeJSON)
	svc := stableSwitchService(t, srv.URL, `dev`, `2026-11-20T08:00:00Z`)

	info := svc.Check()
	if !info.HasUpdate {
		t.Fatalf("发布时间未知时应回退版本号判定，message=%q", info.Message)
	}
}

// TestStableSwitchStableBuildUnaffected 正式版构建仍按语义化版本比较，不受构建时间影响
func TestStableSwitchStableBuildUnaffected(t *testing.T) {
	srv := devReleaseServer(t, stableTimedReleaseJSON)
	// 当前正式版 5.4.0 的构建时间虽晚于 5.5.0 发布时间，版本号仍低于 5.5.0
	svc := stableSwitchService(t, srv.URL, `5.4.0`, `2026-11-20T08:00:00Z`)

	info := svc.Check()
	if !info.HasUpdate {
		t.Fatalf("正式版构建应按版本号提示 5.5.0 为新版本，message=%q", info.Message)
	}
}

// TestDisplayCurrentVersion 展示用当前版本号：构建线注入的分支名 / dev
// 不具版本语义，应回退到 gvt 版本锚点维护的实际版本号。
func TestDisplayCurrentVersion(t *testing.T) {
	cases := []struct {
		name string
		cfg  Config
		want string
	}{
		{`开发构建分支名回退版本号`, Config{BuildChannel: ChannelDev, Current: `master`, BaseVersion: `0.14.16`}, `0.14.16`},
		{`稳定通道分支名回退版本号`, Config{BuildChannel: ChannelStable, Current: `master`, BaseVersion: `0.14.16`}, `0.14.16`},
		{`稳定通道 dev 回退版本号`, Config{BuildChannel: ChannelStable, Current: `dev`, BaseVersion: `0.14.16`}, `0.14.16`},
		{`稳定版 tag 保持原样`, Config{BuildChannel: ChannelStable, Current: `0.14.16`, BaseVersion: `0.14.16`}, `0.14.16`},
		{`稳定版 tag 高于锚点仍按发布版本`, Config{BuildChannel: ChannelStable, Current: `0.15.0`, BaseVersion: `0.14.16`}, `0.15.0`},
		{`开发通道无锚点兜底 dev`, Config{BuildChannel: ChannelDev, Current: `master`}, `dev`},
	}
	for _, c := range cases {
		if got := displayCurrentVersion(c.cfg); strings.Compare(got, c.want) != 0 {
			t.Errorf("%s: displayCurrentVersion = %q，期望 %q", c.name, got, c.want)
		}
	}
}

// TestIsDevBuild 开发构建识别：构建期通道为 dev，或版本号无数字版本段
func TestIsDevBuild(t *testing.T) {
	cases := []struct {
		cfg  Config
		want bool
	}{
		{Config{BuildChannel: ChannelDev, Current: `5.4.0`}, true},
		{Config{BuildChannel: ChannelStable, Current: `dev`}, true},
		{Config{BuildChannel: ChannelStable, Current: `feature/x`}, true},
		{Config{BuildChannel: ChannelStable, Current: `5.4.0`}, false},
		{Config{BuildChannel: ChannelStable, Current: `5.5.0-beta.1`}, false},
	}
	for _, c := range cases {
		if got := isDevBuild(c.cfg); got != c.want {
			t.Errorf("isDevBuild(%+v) = %v，期望 %v", c.cfg, got, c.want)
		}
	}
}

// TestStableReleaseAfterBuild 发布时间与构建时间比较：晚于才算新，相等 / 同日均视为不晚于
func TestStableReleaseAfterBuild(t *testing.T) {
	published, err := time.Parse(time.RFC3339, `2026-11-16T01:02:03Z`)
	if err != nil {
		t.Fatalf("测试时间非法: %v", err)
	}
	cases := []struct {
		name      string
		published time.Time
		buildDate string
		wantAfter bool
		wantOK    bool
	}{
		{`晚于构建`, published, `2026-11-10T00:00:00Z`, true, true},
		{`早于构建`, published, `2026-11-20T00:00:00Z`, false, true},
		{`与构建同秒`, published, `2026-11-16T01:02:03Z`, false, true},
		{`日粒度同日`, published, `2026-11-16`, false, true},
		{`日粒度次日`, published, `2026-11-15`, true, true},
		{`发布时间缺失`, time.Time{}, `2026-11-10T00:00:00Z`, false, false},
		{`构建时间缺失`, published, ``, false, false},
		{`构建时间非法`, published, `not-a-date`, false, false},
	}
	for _, c := range cases {
		after, ok := stableReleaseAfterBuild(c.published, c.buildDate)
		if ok != c.wantOK || after != c.wantAfter {
			t.Errorf("%s: stableReleaseAfterBuild = (%v, %v)，期望 (%v, %v)",
				c.name, after, ok, c.wantAfter, c.wantOK)
		}
	}
}
