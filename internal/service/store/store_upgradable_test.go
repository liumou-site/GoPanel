package service

import (
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// stubUpgradableFetcher 替换平台取数入口并统计调用次数（验证短路/降级路径）
func stubUpgradableFetcher(t *testing.T, result *StoreRepoTagsResult, err error) *int {
	t.Helper()
	original := storeVersionTagFetcher
	calls := 0
	storeVersionTagFetcher = func(*storedata.App, *StoreAppSpec, string) (*StoreRepoTagsResult, error) {
		calls++
		return result, err
	}
	t.Cleanup(func() { storeVersionTagFetcher = original })
	return &calls
}

// sshfsGoApp 复现用户场景：清单 version 停留在 0.4.0，同步落库 tag 为 v0.4.0，
// 项目地址指向 cnb.cool/liuyi178/sshfs-go（上游实际已发布 v0.4.1）。
func sshfsGoApp() *storedata.App {
	return &storedata.App{
		RepoKey:    `official`,
		Ident:      `sshfs-go`,
		Version:    `0.4.0`,
		ImageTag:   `v0.4.0`,
		Repository: `https://cnb.cool/liuyi178/sshfs-go`,
		Type:       `binary`,
	}
}

// TestUpgradableDetectsUnsyncedRelease 商店尚未同步、清单仍是 0.4.0 时，
// 平台最新 tag v0.4.1 仍应让已安装的 v0.4.0 显示可升级。
func TestUpgradableDetectsUnsyncedRelease(t *testing.T) {
	calls := stubUpgradableFetcher(t, &StoreRepoTagsResult{
		Platform: `cnb`, Source: storeTagSourceGit,
		Tags: []StoreRepoTag{{Name: `v0.4.1`}, {Name: `v0.4.0`}, {Name: `v0.3.0`}},
	}, nil)

	if _, up := storeAppUpgradeTarget(sshfsGoApp(), nil, `v0.4.0`, StoreTypeBinary); !up {
		t.Fatal("平台已发布 v0.4.1，已安装 v0.4.0 应判定为可升级")
	}
	if *calls != 1 {
		t.Fatalf("落库 tag 与安装版本相等时应请求平台一次，实际 %d 次", *calls)
	}
}

// TestUpgradableUsesCachedTagWithoutFetch 落库 tag 已领先时零网络开销
func TestUpgradableUsesCachedTagWithoutFetch(t *testing.T) {
	calls := stubUpgradableFetcher(t, nil, errTestVersionTags{})
	app := sshfsGoApp()
	app.ImageTag = `v0.4.1`
	if _, up := storeAppUpgradeTarget(app, nil, `v0.4.0`, StoreTypeBinary); !up {
		t.Fatal("落库 tag v0.4.1 应直接判定可升级")
	}
	if *calls != 0 {
		t.Fatalf("落库 tag 已领先时不应请求平台，实际 %d 次", *calls)
	}
}

// TestUpgradableFallsBackWhenPlatformDown 平台不可读时降级到落库 tag / 清单版本
func TestUpgradableFallsBackWhenPlatformDown(t *testing.T) {
	stubUpgradableFetcher(t, nil, errTestVersionTags{})
	app := sshfsGoApp()
	app.ImageTag = `v0.4.1`
	if _, up := storeAppUpgradeTarget(app, nil, `v0.4.0`, StoreTypeBinary); !up {
		t.Fatal("平台不可读时应按落库 tag 判定")
	}
	app.ImageTag = ``
	app.Version = `0.4.1`
	if _, up := storeAppUpgradeTarget(app, nil, `v0.4.0`, StoreTypeBinary); !up {
		t.Fatal("落库 tag 为空时应按清单版本判定")
	}
}

// TestUpgradableNoFalsePositive 相等 / 更旧 / 滚动标签 / 无版本 tag 均不提示升级
func TestUpgradableNoFalsePositive(t *testing.T) {
	stubUpgradableFetcher(t, &StoreRepoTagsResult{
		Platform: `cnb`, Tags: []StoreRepoTag{{Name: `v0.4.1`}},
	}, nil)

	cases := []struct {
		name      string
		installed string
		app       *storedata.App
	}{
		{name: `版本相等`, installed: `v0.4.1`, app: sshfsGoApp()},
		{name: `安装版本更新`, installed: `v0.5.0`, app: sshfsGoApp()},
		{name: `滚动标签开发版`, installed: `dev`, app: sshfsGoApp()},
		{name: `安装版本为空`, installed: ``, app: sshfsGoApp()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, up := storeAppUpgradeTarget(tc.app, nil, tc.installed, StoreTypeBinary); up {
				t.Fatalf("安装版本 %q 不应提示可升级", tc.installed)
			}
		})
	}

	// 平台只有滚动标签时，firstStoreVersionTagName 返回空，不能误报
	app := sshfsGoApp()
	app.ImageTag = ``
	app.Version = `0.4.0`
	calls := stubUpgradableFetcher(t, &StoreRepoTagsResult{
		Platform: `cnb`, Tags: []StoreRepoTag{{Name: `latest`}, {Name: `dev`}},
	}, nil)
	if _, up := storeAppUpgradeTarget(app, nil, `v0.4.0`, StoreTypeBinary); up {
		t.Fatal("平台只有滚动标签时不应提示可升级")
	}
	if *calls != 1 {
		t.Fatalf("落库 tag 为空时应请求平台一次，实际 %d 次", *calls)
	}
}
