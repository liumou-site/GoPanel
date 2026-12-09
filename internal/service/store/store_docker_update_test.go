// store_docker_update_test.go Docker 更新口径测试：Docker 应用不得再走 tag 版本比较。
package service

import (
	"context"
	"strings"
	"testing"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
)

// TestStoreUpgradeInfoDockerSkipsTagComparison Docker 应用即使平台有新 tag，
// 也不能判定可升级；判定方式必须是 image，且不产生目标 tag。
func TestStoreUpgradeInfoDockerSkipsTagComparison(t *testing.T) {
	stubUpgradableFetcher(t, &StoreRepoTagsResult{
		Platform: `cnb`, Source: storeTagSourceGit,
		Tags: []StoreRepoTag{{Name: `v0.5.0`}},
	}, nil)
	app := &storedata.App{
		Ident: `demo-docker`, RepoKey: `demo`,
		Type: StoreTypeDocker, Version: `v0.4.0`,
		Spec: "schema = \"gopanel.store/v1\"\nident = \"demo-docker\"\nname = \"demo-docker\"\nversion = \"v0.4.0\"\ntype = \"docker\"\n",
	}
	installed := &storedata.Installed{
		Id: 1, Ident: `demo-docker`, Type: StoreTypeDocker,
		Version: `v0.4.0`, WorkDir: t.TempDir(),
	}
	s := &StoreService{}
	info := s.storeUpgradeInfoFor(storeUpgradeInfoParams{App: app, Spec: mustParseStoreSpec(t, app.Spec), Installed: installed, CurrentVersion: installed.Version})
	if strings.Compare(info.Mode, `image`) != 0 {
		t.Fatalf(`Docker 应用应使用镜像判定，实际 %q`, info.Mode)
	}
	if info.Upgradable {
		t.Fatalf(`Docker 应用不应因平台出现新 tag 而判定可升级: %+v`, info)
	}
	if strings.Compare(info.TargetTag, ``) != 0 {
		t.Fatalf(`Docker 应用不应产生目标 tag，实际 %q`, info.TargetTag)
	}
	// 等后台探测结束，避免测试进程残留 goroutine（goleak 会判定失败）
	s.storeDockerAppUpdateStatus(app, installed, time.Second)
}

// mustParseStoreSpec 解析应用描述，失败直接终止用例。
func mustParseStoreSpec(t *testing.T, raw string) *StoreAppSpec {
	t.Helper()
	spec, err := ParseStoreApp([]byte(raw))
	if err != nil {
		t.Fatalf(`解析应用描述失败: %v`, err)
	}
	return spec
}

// TestStoreDockerUpdateListDoesNotBlock 列表路径只读缓存：远端探测再慢也不能
// 阻塞请求（线上 30 秒空白页的回归用例）。
func TestStoreDockerUpdateListDoesNotBlock(t *testing.T) {
	oldImages, oldCheck := storeDockerComposeImages, storeDockerCheckImage
	t.Cleanup(func() {
		storeDockerComposeImages, storeDockerCheckImage = oldImages, oldCheck
	})
	storeDockerComposeImages = func(string) ([]string, error) {
		return []string{`demo:slow`}, nil
	}
	storeDockerCheckImage = func(_ context.Context, _ string) (containersvc.ImageUpdateCheck, error) {
		time.Sleep(150 * time.Millisecond)
		return containersvc.ImageUpdateCheck{}, nil
	}

	app := &storedata.App{Ident: `demo-slow`, RepoKey: `demo`, Type: StoreTypeDocker}
	installed := &storedata.Installed{
		Ident: `demo-slow`, Type: StoreTypeDocker,
		Version: `v1`, WorkDir: t.TempDir(),
	}
	start := time.Now()
	s := &StoreService{}
	status := s.storeDockerAppUpdateStatus(app, installed, 0)
	elapsed := time.Since(start)
	if elapsed > 50*time.Millisecond {
		t.Fatalf(`列表查询不应等待远端探测，实际耗时 %s`, elapsed)
	}
	if status.HasUpdate {
		t.Fatalf(`异步未完成时不应返回更新标记: %+v`, status)
	}
	// 等后台探测结束，避免测试进程残留 goroutine（goleak 会判定失败）
	s.storeDockerAppUpdateStatus(app, installed, time.Second)
}
