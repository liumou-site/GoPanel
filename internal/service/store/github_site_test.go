// github_site_test.go 自定义加速站点 CRUD、统一视图与冷却跳过的 sqlite 单测。
package service

import (
	"context"
	"strings"
	"testing"

	githubsitedata "cnb.cool/liumou178/GoPanel/internal/model/githubsite"
	settingsstore "cnb.cool/liumou178/GoPanel/internal/model/settings/store"
	settingssvc "cnb.cool/liumou178/GoPanel/internal/service/settings/store"
)

// disableDynamicMirrorAPI 单测关闭动态节点 API，避免依赖外网与残留 HTTP 协程。
func disableDynamicMirrorAPI(t *testing.T) {
	t.Helper()
	origin := *settingssvc.GithubAccelGet()
	cfg := origin
	cfg.MirrorAPIURL = ``
	settingssvc.SetGithubAccelDefaults(cfg)
	t.Cleanup(func() { settingssvc.SetGithubAccelDefaults(origin) })
}

// TestGithubSiteCRUDAndCooldown 覆盖创建去重、启停、失败冷却、恢复与删除。
func TestGithubSiteCRUDAndCooldown(t *testing.T) {
	newStoreTestEnv(t)
	disableDynamicMirrorAPI(t)
	originProbe := githubSiteAsyncProbeFn
	githubSiteAsyncProbeFn = func(string, string) {}
	t.Cleanup(func() { githubSiteAsyncProbeFn = originProbe })

	disabled := false
	if _, err := GithubSiteCreate(&githubsitedata.SiteInput{
		Name: `bad`, Prefix: `http://plain.example/`,
	}); err == nil {
		t.Fatal(`非 https 前缀应被拒绝`)
	}
	uuid, err := GithubSiteCreate(&githubsitedata.SiteInput{
		Name: `站点A`, Prefix: `https://a.example/`,
	})
	if err != nil {
		t.Fatalf("创建站点失败: %v", err)
	}
	if _, err = GithubSiteCreate(&githubsitedata.SiteInput{
		Name: `站点B`, Prefix: `https://a.example/`,
	}); err == nil {
		t.Fatal(`重复前缀应被拒绝`)
	}
	if _, err = GithubSiteCreate(&githubsitedata.SiteInput{
		Name: `站点A`, Prefix: `https://b.example/`,
	}); err == nil {
		t.Fatal(`重复名称应被拒绝`)
	}

	rows, err := GithubSiteList(context.Background())
	if err != nil {
		t.Fatalf("读取站点视图失败: %v", err)
	}
	custom := 0
	for _, row := range rows {
		if strings.Compare(row.Source, githubsitedata.SourceCustom) == 0 {
			custom++
			if strings.Compare(row.Name, `站点A`) != 0 || strings.Compare(row.Online, githubsitedata.OnlineUnknown) != 0 {
				t.Errorf("自定义站点视图异常: %+v", row)
			}
		}
	}
	if custom != 1 {
		t.Fatalf("期望 1 条自定义站点，实际 %d", custom)
	}

	if err = GithubSiteUpdate(uuid, &githubsitedata.SiteInput{
		Name: `站点A`, Prefix: `https://a.example/`, Enabled: &disabled,
	}); err != nil {
		t.Fatalf("停用站点失败: %v", err)
	}

	target := `https://github.com/o/r/releases/download/v1/app.tar.gz`
	candidates := []string{`https://a.example/` + strings.TrimPrefix(target, `https://github.com/`), target}
	got := filterAvailableGithubCandidates(candidates)
	if len(got) != 1 || strings.Compare(got[0], target) != 0 {
		t.Fatalf("停用站点应被过滤并保留直连: %v", got)
	}

	if err = GithubSiteUpdate(uuid, &githubsitedata.SiteInput{
		Name: `站点A`, Prefix: `https://a.example/`, Enabled: newTrue(),
	}); err != nil {
		t.Fatalf("启用站点失败: %v", err)
	}
	GithubSiteRecordFailure(`https://a.example/`)
	GithubSiteRecordFailure(`https://a.example/`)
	if row, err := siteRepo.GetByUuid(uuid); err != nil || row.FailCount != 2 || !row.InCooldown(utilNowUnix()) {
		t.Fatalf("连续失败应累计并进入冷却: %+v, err=%v", row, err)
	}
	if got = filterAvailableGithubCandidates(candidates); len(got) != 1 || strings.Compare(got[0], target) != 0 {
		t.Fatalf("冷却期站点应被跳过: %v", got)
	}
	GithubSiteRecover(`https://a.example/`)
	if row, err := siteRepo.GetByUuid(uuid); err != nil || row.FailCount != 0 || row.CooldownUntil != 0 {
		t.Fatalf("恢复应清零失败计数与冷却: %+v, err=%v", row, err)
	}

	if err = GithubSiteDelete(uuid); err != nil {
		t.Fatalf("删除站点失败: %v", err)
	}
	rows, _ = GithubSiteList(context.Background())
	for _, row := range rows {
		if strings.Compare(row.Source, githubsitedata.SourceCustom) == 0 {
			t.Fatalf("删除后不应仍有自定义站点: %+v", row)
		}
	}
}

// TestGithubSiteProbeCandidates 停用的自定义站点不参与巡检候选。
func TestGithubSiteProbeCandidates(t *testing.T) {
	newStoreTestEnv(t)
	disableDynamicMirrorAPI(t)
	originProbe := githubSiteAsyncProbeFn
	githubSiteAsyncProbeFn = func(string, string) {}
	t.Cleanup(func() { githubSiteAsyncProbeFn = originProbe })

	disabled := false
	uuid, err := GithubSiteCreate(&githubsitedata.SiteInput{Name: `站点C`, Prefix: `https://c.example/`})
	if err != nil {
		t.Fatalf("创建站点失败: %v", err)
	}
	if err = GithubSiteUpdate(uuid, &githubsitedata.SiteInput{
		Name: `站点C`, Prefix: `https://c.example/`, Enabled: &disabled,
	}); err != nil {
		t.Fatalf("停用站点失败: %v", err)
	}
	cfg := *settingsstore.DefaultGithubAccelSettings()
	cfg.MirrorAPIURL = ``
	got := githubSiteProbeCandidates(context.Background(), cfg)
	for _, prefix := range got {
		if strings.Compare(prefix, `https://c.example/`) == 0 {
			t.Fatalf("停用站点不应进入巡检候选: %v", got)
		}
	}
	if len(got) == 0 {
		t.Fatal(`内置镜像应始终进入巡检候选`)
	}
}

// newTrue 返回启用布尔指针（表驱动入参用）。
func newTrue() *bool {
	value := true
	return &value
}
