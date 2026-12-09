package upgrade

// auto_test.go 自动检查更新的纯逻辑与去重流程（注入发布接口与通知函数）。

import (
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"
)

// upgradedataInfoForTest 构造检查结果（测试键生成用）
func upgradedataInfoForTest(channel, latestVersion string, latestBuiltAt int64) upgradedata.Info {
	return upgradedata.Info{Channel: channel, LatestVersion: latestVersion, LatestBuiltAt: latestBuiltAt}
}

// osStat 供测试断言文件存在（避免直接引 os 与上面的导入冲突语义不清）
var osStat = os.Stat

func TestParseAutoInterval(t *testing.T) {
	cases := []struct {
		raw  string
		want time.Duration
	}{
		{``, autoCheckInterval},
		{`6h`, 6 * time.Hour},
		{`30m`, 30 * time.Minute},
		{`0`, 0},
		{`off`, 0},
		{`never`, 0},
		{`disabled`, 0},
		{`垃圾值`, autoCheckInterval},     // 非法取值回退缺省
		{`-1h`, autoCheckInterval},     // 负值非法，回退缺省
		{`DEFAULT`, autoCheckInterval}, // 大小写不敏感
	}
	for _, c := range cases {
		if got := parseAutoInterval(c.raw); got != c.want {
			t.Fatalf("parseAutoInterval(%q) 应为 %v，实际 %v", c.raw, c.want, got)
		}
	}
}

func TestNotifyKeyOf(t *testing.T) {
	stable := upgradedataInfoForTest(`stable`, `5.4.1`, 0)
	if got := notifyKeyOf(stable); strings.Compare(got, `stable@v5.4.1`) != 0 {
		t.Fatalf("稳定通道键应为版本号，实际 %q", got)
	}
	dev := upgradedataInfoForTest(ChannelDev, `dev`, 1727678395)
	if got := notifyKeyOf(dev); strings.Compare(got, `dev@1727678395`) != 0 {
		t.Fatalf("开发通道键应为发布时间，实际 %q", got)
	}
	// 开发通道版本号恒为 dev，只有发布时间能区分构建
	same := upgradedataInfoForTest(ChannelDev, `dev`, 1727678395)
	if strings.Compare(notifyKeyOf(dev), notifyKeyOf(same)) != 0 {
		t.Fatal("同一发布时间的键应相同")
	}
	other := upgradedataInfoForTest(ChannelDev, `dev`, 1727681995)
	if strings.Compare(notifyKeyOf(dev), notifyKeyOf(other)) == 0 {
		t.Fatal("不同发布时间的键应不同")
	}
}

// TestAutoCheckOnceNotifiesOnce 自动检查去重：首次推送通知并落盘标记，
// 再次检查同一构建不重复推送；标记恢复后（如新构建）重新推送。
func TestAutoCheckOnceNotifiesOnce(t *testing.T) {
	srv := devReleaseServer(t, devReleaseJSON)
	svc := devCheckService(t, srv.URL, "2026-09-29T05:00:00Z") // 当前构建早于发布方 → 有新构建

	// 通知与落盘均重定向到测试内收集器 / 临时目录
	var mu sync.Mutex
	var published []string
	origPublish := publishNotify
	publishNotify = func(level, title, content string) {
		mu.Lock()
		published = append(published, title)
		mu.Unlock()
	}
	t.Cleanup(func() { publishNotify = origPublish })
	origDir := configDirFn
	tmp := t.TempDir()
	configDirFn = func() string { return tmp } // 固定目录：保存与断言必须同址
	t.Cleanup(func() { configDirFn = origDir })

	svc.autoCheckOnce()
	if len(published) != 1 {
		t.Fatalf("首次检查应推送 1 条通知，实际 %d", len(published))
	}
	if strings.Compare(svc.notified.Key, ``) == 0 {
		t.Fatal("推送后应记录去重标记")
	}
	if _, err := osStat(notifiedStatePath()); err != nil {
		t.Fatalf("去重标记应已落盘: %v", err)
	}

	svc.autoCheckOnce()
	if len(published) != 1 {
		t.Fatalf("同一构建不应重复推送，实际 %d 条", len(published))
	}

	// 标记清空（模拟新构建尚未通知过）→ 再次推送
	svc.mu.Lock()
	svc.notified = notifiedState{}
	svc.mu.Unlock()
	svc.autoCheckOnce()
	if len(published) != 2 {
		t.Fatalf("清空标记后应重新推送，实际 %d 条", len(published))
	}
}

// TestLastCheckCache LastCheck 返回最近一次自动检查的结果与时间
func TestLastCheckCache(t *testing.T) {
	srv := devReleaseServer(t, devReleaseJSON)
	svc := devCheckService(t, srv.URL, "2026-10-01T05:00:00Z") // 当前构建晚于发布方 → 已是最新

	origDir := configDirFn
	tmp := t.TempDir()
	configDirFn = func() string { return tmp }
	t.Cleanup(func() { configDirFn = origDir })

	if info, at := svc.LastCheck(); info != nil || at != 0 {
		t.Fatal("未执行过自动检查时应返回 nil / 0")
	}
	svc.autoCheckOnce()
	info, at := svc.LastCheck()
	if info == nil || at == 0 {
		t.Fatalf("检查后应返回结果，实际 %v / %d", info, at)
	}
	if info.HasUpdate {
		t.Fatalf("晚于发布方的构建不应提示更新，message=%q", info.Message)
	}
}
