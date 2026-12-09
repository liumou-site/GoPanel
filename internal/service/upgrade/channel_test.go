package upgrade

import (
	"strings"
	"testing"
)

// 更新通道：归一化/标签、Releases API 的按通道解析、通道选择持久化。

func TestNormalizeChannel(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{`stable`, ChannelStable},
		{` STABLE `, ChannelStable},
		{`dev`, ChannelDev},
		{` Dev `, ChannelDev},
		{``, ``},
		{`beta`, ``},
		{`测试`, ``},
	}
	for _, c := range cases {
		if got := NormalizeChannel(c.in); strings.Compare(got, c.want) != 0 {
			t.Errorf("NormalizeChannel(%q) = %q, 期望 %q", c.in, got, c.want)
		}
	}
}

func TestChannelLabel(t *testing.T) {
	if got := ChannelLabel(ChannelStable); strings.Compare(got, `稳定版`) != 0 {
		t.Errorf("稳定版标签错误: %q", got)
	}
	if got := ChannelLabel(ChannelDev); strings.Compare(got, `开发版`) != 0 {
		t.Errorf("开发版标签错误: %q", got)
	}
	if got := ChannelLabel(`beta`); strings.Compare(got, ``) != 0 {
		t.Errorf("未知通道标签应为空: %q", got)
	}
}

func TestParseReleaseAPIResponseDevPrefersPrereleaseOnTie(t *testing.T) {
	// 同一数值版本同时存在正式版与预发布：开发通道偏向预发布构建，稳定通道取正式版
	body := []byte(`[{"tag_name":"v1.3.0-beta.2","prerelease":true},{"tag_name":"v1.3.0","prerelease":false}]`)
	dev, err := parseReleaseBodyForTest(body, ChannelDev)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if strings.Compare(dev.Version, "1.3.0-beta.2") != 0 {
		t.Fatalf("开发通道数值相同应偏向预发布，实际 %q", dev.Version)
	}
	stable, err := parseReleaseBodyForTest(body, ChannelStable)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if strings.Compare(stable.Version, "1.3.0") != 0 {
		t.Fatalf("稳定通道应取正式版 1.3.0，实际 %q", stable.Version)
	}
}

func TestParseReleaseAPIResponseDevChannel(t *testing.T) {
	body := []byte(`[{"tag_name":"v2.0.0-beta.1","prerelease":true},{"tag_name":"v1.9.9","prerelease":false}]`)
	info, err := parseReleaseBodyForTest(body, ChannelDev)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if strings.Compare(info.Version, "2.0.0-beta.1") != 0 {
		t.Fatalf("开发通道应取预发布 2.0.0-beta.1，实际 %q", info.Version)
	}
}

func TestParseReleaseAPIResponseDevSkipsHotfix(t *testing.T) {
	// 列表按时间倒序：热修复 v5.4.2 晚于 v5.5.0-beta.1 发布，
	// 开发通道仍应跟踪版本号更高的预发布构建
	body := []byte(`[{"tag_name":"v5.4.2","prerelease":false},{"tag_name":"v5.5.0-beta.1","prerelease":true}]`)
	info, err := parseReleaseBodyForTest(body, ChannelDev)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if strings.Compare(info.Version, "5.5.0-beta.1") != 0 {
		t.Fatalf("开发通道应取 5.5.0-beta.1，实际 %q", info.Version)
	}
}

func TestParseReleaseAPIResponseSkipsDraft(t *testing.T) {
	// 草稿仅维护者可见，任何通道都不作为更新来源
	body := []byte(`[{"tag_name":"v2.0.0","draft":true},{"tag_name":"v1.9.9","prerelease":false}]`)
	for _, channel := range []string{ChannelStable, ChannelDev} {
		info, err := parseReleaseBodyForTest(body, channel)
		if err != nil {
			t.Fatalf("解析失败: %v", err)
		}
		if strings.Compare(info.Version, "1.9.9") != 0 {
			t.Fatalf("%s 通道应跳过草稿取 1.9.9，实际 %q", channel, info.Version)
		}
	}
}

func TestComparePrereleaseSuffix(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"beta.2", "beta.1", 1},
		{"beta.10", "beta.9", 1}, // 数字分段按数值比较
		{"beta.1", "beta.1", 0},
		{"rc1", "beta.1", 1},  // 字典序 rc > beta
		{"beta.1", "beta", 1}, // 分段更多者更新
		{"alpha.2", "beta.10", -1},
	}
	for _, c := range cases {
		if got := comparePrereleaseSuffix(c.a, c.b); got != c.want {
			t.Errorf("comparePrereleaseSuffix(%q, %q) = %d, 期望 %d", c.a, c.b, got, c.want)
		}
	}
}

func TestChannelStore(t *testing.T) {
	dir := t.TempDir()

	// 无文件时回退环境变量默认值，均无则用稳定版
	if got := newChannelStore(dir, `dev`, ``).get(); strings.Compare(got, ChannelDev) != 0 {
		t.Fatalf("环境变量默认值 dev 未生效: %q", got)
	}
	if got := newChannelStore(dir, `beta`, ``).get(); strings.Compare(got, DefaultChannel) != 0 {
		t.Fatalf("非法环境变量应回退默认通道: %q", got)
	}
	// 构建期版本类型作为默认通道：dev 构建默认开发通道，环境变量可覆盖
	if got := newChannelStore(dir, ``, ChannelDev).get(); strings.Compare(got, ChannelDev) != 0 {
		t.Fatalf("构建类型 dev 应作为默认通道: %q", got)
	}
	if got := newChannelStore(dir, `stable`, ChannelDev).get(); strings.Compare(got, ChannelStable) != 0 {
		t.Fatalf("环境变量应优先于构建类型默认值: %q", got)
	}

	// 切换后落盘，重新加载应从文件恢复（文件优先于环境变量默认值）
	store := newChannelStore(dir, `dev`, ``)
	if err := store.set(`stable`); err != nil {
		t.Fatalf("切换通道失败: %v", err)
	}
	if got := store.get(); strings.Compare(got, ChannelStable) != 0 {
		t.Fatalf("切换后应为 stable，实际 %q", got)
	}
	if got := newChannelStore(dir, `dev`, ChannelDev).get(); strings.Compare(got, ChannelStable) != 0 {
		t.Fatalf("文件持久化应优先于环境变量与构建类型默认值，实际 %q", got)
	}

	// 非法通道拒绝且不落盘
	if err := store.set(`beta`); err == nil {
		t.Fatal("非法通道应被拒绝")
	}
	if err := store.set(``); err == nil {
		t.Fatal("空通道应被拒绝")
	}
	if got := store.get(); strings.Compare(got, ChannelStable) != 0 {
		t.Fatalf("被拒绝的切换不应影响当前通道，实际 %q", got)
	}
}
