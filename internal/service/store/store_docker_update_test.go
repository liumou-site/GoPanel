// store_docker_update_test.go Docker 更新口径测试：Docker 应用不得再走 tag 版本比较。
package service

import (
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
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
	info := s.storeUpgradeInfoFor(app, mustParseStoreSpec(t, app.Spec), installed, installed.Version)
	if info.Mode != `image` {
		t.Fatalf(`Docker 应用应使用镜像判定，实际 %q`, info.Mode)
	}
	if info.Upgradable {
		t.Fatalf(`Docker 应用不应因平台出现新 tag 而判定可升级: %+v`, info)
	}
	if info.TargetTag != `` {
		t.Fatalf(`Docker 应用不应产生目标 tag，实际 %q`, info.TargetTag)
	}
	if info.Warning == `` {
		t.Fatalf(`缺少编排镜像时应给出无法检测的原因: %+v`, info)
	}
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
