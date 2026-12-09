// store_upgrade_target_test.go 已安装应用更新检测的回归测试：
// tag 前缀以平台为准、已是最新标记、主动检查强制刷新快照、Docker 只认镜像 tag。
package service

import (
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// TestLatestUpgradeTagKeepsPlatformPrefix 平台发布无 v 的 tag 时，目标版本
// 必须原样返回 0.1.18（不能强行补 v），带 v 的平台同样原样保留。
func TestLatestUpgradeTagKeepsPlatformPrefix(t *testing.T) {
	cases := []struct {
		name string
		tags []StoreRepoTag
		want string
	}{
		{name: `无 v 前缀`, tags: []StoreRepoTag{{Name: `0.1.18`}, {Name: `0.1.17`}}, want: `0.1.18`},
		{name: `带 v 前缀`, tags: []StoreRepoTag{{Name: `v0.4.2`}, {Name: `v0.4.1`}}, want: `v0.4.2`},
		{name: `混合发版按最高版本`, tags: []StoreRepoTag{{Name: `v0.1.18`}, {Name: `0.1.10`}}, want: `v0.1.18`},
		{name: `滚动标签不参与`, tags: []StoreRepoTag{{Name: `dev`}, {Name: `0.1.9`}}, want: `0.1.9`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := &StoreRepoTagsResult{Tags: tc.tags, Source: storeTagSourceGit}
			got := firstStoreVersionTagName(result.Tags)
			if strings.Compare(got, tc.want) != 0 {
				t.Fatalf(`最新 tag = %q, want %q`, got, tc.want)
			}
			if newer := storeNewerUpgradeTag(result, `0.1.7`); strings.Compare(newer, ``) == 0 {
				t.Fatalf(`0.1.7 应能检测到更新（tags=%v）`, tc.tags)
			}
		})
	}
}

// TestIsLatestWithMixedVersionTags 已是最新版本时给出 IsLatest，且 tag 原样展示。
func TestIsLatestWithMixedVersionTags(t *testing.T) {
	applyFetcher := stubUpgradableFetcher(t, &StoreRepoTagsResult{
		Platform: `cnb`, Source: storeTagSourceGit,
		Tags: []StoreRepoTag{{Name: `v0.1.18`}, {Name: `0.1.10`}},
	}, nil)
	_ = applyFetcher
	setupImageTagSyncEnv(t)

	app := &storedata.App{
		RepoKey: `official`, Ident: `share-go`, Version: `0.1.7`, Type: `binary`,
		Repository: `https://cnb.cool/liuyi178/share-go`,
		Spec: "schema = \"gopanel.store/v1\"\nident = \"share-go\"\nname = \"share-go\"\n" +
			"version = \"0.1.7\"\ntype = \"binary\"\n[binary]\nurl = \"https://x/app.tar.gz\"\n" +
			"binary_path = \"app\"\nunit = \"[Service]\\nExecStart=${BINARY}\\n\"\n",
	}
	// 列表路径只读本地快照（冷缓存不再同步拉平台），先模拟一次已完成同步。
	storeAppTagSnapshotSave(app, StoreTypeBinary, &StoreRepoTagsResult{
		Platform: `cnb`, Source: storeTagSourceGit,
		Tags: []StoreRepoTag{{Name: `v0.1.18`}, {Name: `0.1.10`}},
	}, nil)
	s := &StoreService{}
	info := s.storeUpgradeInfoFor(storeUpgradeInfoParams{
		App: app, Installed: &storedata.Installed{Type: StoreTypeBinary},
		CurrentVersion: `v0.1.18`,
	})
	if info.Upgradable || strings.Compare(info.TargetTag, ``) != 0 {
		t.Fatalf(`当前已是最新，不应可升级: %+v`, info)
	}
	if !info.IsLatest || strings.Compare(info.LatestVersion, `v0.1.18`) != 0 {
		t.Fatalf(`应标记已是最新并展示平台 tag: %+v`, info)
	}

	// 当前版本落后：目标 tag 用平台原文，且不标「已是最新」
	info2 := s.storeUpgradeInfoFor(storeUpgradeInfoParams{
		App: app, Installed: &storedata.Installed{Type: StoreTypeBinary},
		CurrentVersion: `0.1.7`,
	})
	if !info2.Upgradable || strings.Compare(info2.TargetTag, `v0.1.18`) != 0 || info2.IsLatest {
		t.Fatalf(`落后版本应可升级且目标用平台 tag: %+v`, info2)
	}
}

// TestVersionInPlatformTags 更新请求只接受平台真实存在的 tag（防注入）。
func TestVersionInPlatformTags(t *testing.T) {
	stubUpgradableFetcher(t, &StoreRepoTagsResult{
		Source: storeTagSourceGit,
		Tags:   []StoreRepoTag{{Name: `v0.1.18`}},
	}, nil)
	setupImageTagSyncEnv(t)
	app := &storedata.App{
		RepoKey: `official`, Ident: `share-go`, Version: `0.1.7`, Type: `binary`,
		Repository: `https://cnb.cool/liuyi178/share-go`,
		Spec:       "schema = \"gopanel.store/v1\"\nident = \"share-go\"\nversion = \"0.1.7\"\ntype = \"binary\"\n",
	}
	s := &StoreService{}
	if !s.storeVersionInPlatformTags(app, nil, StoreTypeBinary, `v0.1.18`) {
		t.Fatal(`平台存在的 tag 应通过校验`)
	}
	if s.storeVersionInPlatformTags(app, nil, StoreTypeBinary, `0.1.18`) {
		t.Fatal(`平台 tag 带 v 时，无 v 的自定义值不应通过校验`)
	}
	if s.storeVersionInPlatformTags(app, nil, StoreTypeBinary, `../evil`) {
		t.Fatal(`非法 tag 不应通过校验`)
	}
}
