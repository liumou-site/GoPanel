// store_version_registry_test.go 安装版本取数口径：以制品库实际存在的镜像 tag 为准。
package service

import (
	"errors"
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// stubTagFetchers 替换两个数据源入口（单测不访问真实平台/制品库）。
func stubTagFetchers(t *testing.T, registry func(*StoreAppSpec, string) (*StoreRepoTagsResult, error),
	git func(string) (*StoreRepoTagsResult, error), gitCalls *int) {
	t.Helper()
	origRegistry, origGit := storeRegistryTagFetcher, storeGitTagFetcher
	storeRegistryTagFetcher = registry
	storeGitTagFetcher = func(url string) (*StoreRepoTagsResult, error) {
		*gitCalls++
		return git(url)
	}
	t.Cleanup(func() {
		storeRegistryTagFetcher, storeGitTagFetcher = origRegistry, origGit
	})
}

func cnbImageSpec() *StoreAppSpec {
	return &StoreAppSpec{
		Channels: []StoreChannel{{Name: StoreChannelStable, Image: `docker.cnb.cool/owner/app:${STORE_IMAGE_TAG}`, Default: true}},
	}
}

func cnbImageApp() *storedata.App {
	return &storedata.App{RepoKey: `official`, Ident: `demo`, Repository: `https://cnb.cool/owner/demo`}
}

// TestStoreAppVersionTagsUsesActualImageTags 制品库实际镜像 tag 优先，Git tag 完全不参与。
func TestStoreAppVersionTagsUsesActualImageTags(t *testing.T) {
	gitCalls := 0
	stubTagFetchers(t,
		func(*StoreAppSpec, string) (*StoreRepoTagsResult, error) {
			return &StoreRepoTagsResult{Platform: `cnb`, Source: storeTagSourceRegistry,
				Tags: []StoreRepoTag{{Name: `v2.0.0`}, {Name: `v1.9.0`}}}, nil
		},
		func(string) (*StoreRepoTagsResult, error) {
			return &StoreRepoTagsResult{Source: storeTagSourceGit,
				Tags: []StoreRepoTag{{Name: `v1.9.1`}}}, nil // 仓库 tag 还在但镜像已被清理
		}, &gitCalls)
	got, err := storeAppVersionTags(cnbImageApp(), cnbImageSpec())
	if err != nil {
		t.Fatalf("取数失败: %v", err)
	}
	if gitCalls != 0 {
		t.Fatalf("CNB 制品库镜像不应回落 Git tag，实际调用 %d 次", gitCalls)
	}
	if got.Source != storeTagSourceRegistry || len(got.Tags) != 2 || got.Tags[0].Name != `v2.0.0` {
		t.Fatalf("应以制品库实际镜像 tag 为准: %+v", got)
	}
	for _, tag := range got.Tags {
		if tag.Name == `v1.9.1` {
			t.Fatal("已被清理、只剩仓库 tag 的版本不应出现在安装版本列表")
		}
	}
}

// TestStoreAppVersionTagsRegistryUnavailableNoGitFallback 制品库不可读时宁可降级报错，
// 不能用仓库 Git tag 冒充实际可拉取的镜像版本。
func TestStoreAppVersionTagsRegistryUnavailableNoGitFallback(t *testing.T) {
	gitCalls := 0
	stubTagFetchers(t,
		func(*StoreAppSpec, string) (*StoreRepoTagsResult, error) {
			return nil, errors.New(`未配置 CNB 访问令牌`)
		},
		func(string) (*StoreRepoTagsResult, error) {
			return &StoreRepoTagsResult{Source: storeTagSourceGit,
				Tags: []StoreRepoTag{{Name: `v1.9.1`}}}, nil
		}, &gitCalls)
	_, err := storeAppVersionTags(cnbImageApp(), cnbImageSpec())
	if err == nil || !strings.Contains(err.Error(), `实际镜像 tag 不可用`) {
		t.Fatalf("制品库不可读应明确报错，实际: %v", err)
	}
	if gitCalls != 0 {
		t.Fatalf("不能用 Git tag 冒充镜像 tag，实际调用 %d 次", gitCalls)
	}
}

// TestStoreAppVersionTagsNonCNBImageUsesGit 非 CNB 制品库镜像仍沿用项目 Git tag。
func TestStoreAppVersionTagsNonCNBImageUsesGit(t *testing.T) {
	gitCalls := 0
	spec := &StoreAppSpec{Channels: []StoreChannel{{Name: StoreChannelStable,
		Image: `docker.io/library/nginx:${STORE_IMAGE_TAG}`, Default: true}}}
	stubTagFetchers(t,
		func(*StoreAppSpec, string) (*StoreRepoTagsResult, error) {
			t.Fatal("非 CNB 制品库镜像不应请求制品库")
			return nil, nil
		},
		func(string) (*StoreRepoTagsResult, error) {
			return &StoreRepoTagsResult{Platform: `github`, Source: storeTagSourceGit,
				Tags: []StoreRepoTag{{Name: `v3.0.0`}}}, nil
		}, &gitCalls)
	got, err := storeAppVersionTags(cnbImageApp(), spec)
	if err != nil || gitCalls != 1 || got.Tags[0].Name != `v3.0.0` {
		t.Fatalf("非 CNB 镜像应取 Git tag: got=%+v err=%v calls=%d", got, err, gitCalls)
	}
}

// TestStoreAppTagsSupportedWithoutRepoURL 没写项目地址、但镜像在 CNB 制品库时仍可拉实际镜像 tag。
func TestStoreAppTagsSupportedWithoutRepoURL(t *testing.T) {
	app := &storedata.App{Ident: `demo`, Spec: `
schema = "gopanel.store/v1"
ident  = "demo"
[[channels]]
name  = "stable"
image = "docker.cnb.cool/owner/demo:latest"
`}
	supported, platform := storeAppTagsSupported(app)
	if !supported || platform != `cnb` {
		t.Fatalf("CNB 制品库镜像应支持拉取版本列表，实际 (%v,%q)", supported, platform)
	}
}

// TestStoreSpecHasCNBRegistryImage 编排里的 CNB 镜像同样算制品库托管。
func TestStoreSpecHasCNBRegistryImage(t *testing.T) {
	if !storeSpecHasCNBRegistryImage(&StoreAppSpec{
		Compose: "services:\n  app:\n    image: docker.cnb.cool/owner/app:latest\n",
	}) {
		t.Fatal("编排 image 指向 CNB 制品库时应识别为托管镜像")
	}
	if storeSpecHasCNBRegistryImage(&StoreAppSpec{
		Compose: "services:\n  app:\n    image: postgres:18\n",
	}) {
		t.Fatal("Docker Hub 官方镜像不应识别为 CNB 制品库镜像")
	}
}

// TestAppRepoTagsDegradesWhenRegistryUnavailable 制品库取不到 tag 时，
// 版本列表接口不再返回错误，而是空列表 + warning，安装向导可手填自定义 tag。
func TestAppRepoTagsDegradesWhenRegistryUnavailable(t *testing.T) {
	repo := setupImageTagSyncEnv(t)
	const specTOML = `
schema  = "gopanel.store/v1"
ident   = "demo-warning"
name    = "Demo"
version = "1.0.0"
compose = """
services:
  app:
    image: docker.cnb.cool/owner/app:${STORE_IMAGE_TAG}
"""
[[channels]]
name  = "stable"
image = "docker.cnb.cool/owner/app:${STORE_IMAGE_TAG}"
`
	if err := repo.Upsert(&storedata.App{
		RepoKey: `official`, Ident: `demo-warning`, Name: `Demo`, Version: `1.0.0`,
		Repository: `https://cnb.cool/owner/demo`, Spec: specTOML,
	}); err != nil {
		t.Fatalf("写入应用失败: %v", err)
	}
	repoKey, ident := `official`, `demo-warning`
	app, err := repo.GetBy(&storedata.AppQueryRequest{RepoKey: &repoKey, Ident: &ident})
	if err != nil || app == nil {
		t.Fatalf("读取应用失败: %v", err)
	}

	orig := storeRegistryTagFetcher
	storeRegistryTagFetcher = func(*StoreAppSpec, string) (*StoreRepoTagsResult, error) {
		return nil, errors.New(`未配置 CNB 访问令牌（GOPANEL_CNB_TOKEN）`)
	}
	t.Cleanup(func() { storeRegistryTagFetcher = orig })

	result, err := (&StoreService{}).AppRepoTags(app.Id)
	if err != nil {
		t.Fatalf("tag 拉取失败不应让接口返回错误: %v", err)
	}
	if result == nil || len(result.Tags) != 0 || !strings.Contains(result.Warning, `GOPANEL_CNB_TOKEN`) {
		t.Fatalf("应返回空列表与取数原因，实际 %+v", result)
	}
}
