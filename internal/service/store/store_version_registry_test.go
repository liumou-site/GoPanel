// store_version_registry_test.go 安装版本取数口径：Docker 应用以镜像实际存在的
// tag 为准，二进制应用按项目 Git tag，两条链路互不掺假。
package service

import (
	"errors"
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// stubTagFetchers 替换数据源入口（单测不访问真实平台/镜像仓库）。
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

// stubImageV2Tags 替换标准镜像仓库 v2 取数入口（单测不访问真实镜像仓库）
func stubImageV2Tags(t *testing.T, fn func(host, path string) (*StoreRepoTagsResult, error)) {
	t.Helper()
	original := storeImageV2TagFetcher
	storeImageV2TagFetcher = fn
	t.Cleanup(func() { storeImageV2TagFetcher = original })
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
	got, err := storeAppVersionTags(cnbImageApp(), cnbImageSpec(), ``)
	if err != nil {
		t.Fatalf("取数失败: %v", err)
	}
	if gitCalls != 0 {
		t.Fatalf("CNB 制品库镜像不应回落 Git tag，实际调用 %d 次", gitCalls)
	}
	if strings.Compare(got.Source, storeTagSourceRegistry) != 0 || len(got.Tags) != 2 || strings.Compare(got.Tags[0].Name, `v2.0.0`) != 0 {
		t.Fatalf("应以制品库实际镜像 tag 为准: %+v", got)
	}
	for _, tag := range got.Tags {
		if strings.Compare(tag.Name, `v1.9.1`) == 0 {
			t.Fatal("已被清理、只剩仓库 tag 的版本不应出现在安装版本列表")
		}
	}
}

// TestStoreAppVersionTagsRegistryUnavailableNoGitFallback 制品库不可读且标准镜像
// 接口也不可用时，宁可降级报错，也不能用仓库 Git tag 冒充实际可拉取的镜像版本。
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
	stubImageV2Tags(t, func(host, path string) (*StoreRepoTagsResult, error) {
		return nil, errors.New(`镜像仓库接口返回 HTTP 401`)
	})
	_, err := storeAppVersionTags(cnbImageApp(), cnbImageSpec(), ``)
	if err == nil || !strings.Contains(err.Error(), `实际镜像 tag 不可用`) {
		t.Fatalf("镜像仓库不可读应明确报错，实际: %v", err)
	}
	if gitCalls != 0 {
		t.Fatalf("不能用 Git tag 冒充镜像 tag，实际调用 %d 次", gitCalls)
	}
	// 原因聚合应同时包含 OpenAPI 与标准接口两侧的原因
	if !strings.Contains(err.Error(), `未配置 CNB 访问令牌`) {
		t.Fatalf("报错应保留令牌缺失的具体原因，实际: %v", err)
	}
}

// TestStoreAppVersionTagsNonCNBImageUsesImageTags 非 CNB 制品库镜像走标准
// Registry v2 的镜像标签，不再回落项目 Git tag。
func TestStoreAppVersionTagsNonCNBImageUsesImageTags(t *testing.T) {
	gitCalls := 0
	stubTagFetchers(t,
		func(*StoreAppSpec, string) (*StoreRepoTagsResult, error) {
			t.Fatal("非 CNB 制品库镜像不应请求 CNB OpenAPI")
			return nil, nil
		},
		func(string) (*StoreRepoTagsResult, error) {
			return &StoreRepoTagsResult{Platform: `github`, Source: storeTagSourceGit,
				Tags: []StoreRepoTag{{Name: `v3.0.0`}}}, nil
		}, &gitCalls)
	stubImageV2Tags(t, func(host, path string) (*StoreRepoTagsResult, error) {
		if strings.Compare(host, `docker.io`) != 0 || strings.Compare(path, `library/nginx`) != 0 {
			t.Fatalf("应按 Docker Hub 官方镜像路径请求，实际 %s/%s", host, path)
		}
		return &StoreRepoTagsResult{Platform: `registry`, Source: storeTagSourceRegistry,
			Tags: []StoreRepoTag{{Name: `1.29.1`}}}, nil
	})
	spec := &StoreAppSpec{Channels: []StoreChannel{{Name: StoreChannelStable,
		Image: `docker.io/library/nginx:${STORE_IMAGE_TAG}`, Default: true}}}
	got, err := storeAppVersionTags(cnbImageApp(), spec, ``)
	if err != nil || gitCalls != 0 {
		t.Fatalf("非 CNB 镜像应取镜像标签而非 Git tag: got=%+v err=%v calls=%d", got, err, gitCalls)
	}
	if strings.Compare(got.Source, storeTagSourceRegistry) != 0 || len(got.Tags) != 1 || strings.Compare(got.Tags[0].Name, `1.29.1`) != 0 {
		t.Fatalf("应以镜像仓库实际 tag 为准: %+v", got)
	}
}

// TestStoreAppVersionTagsBinaryUsesGitOnly 二进制应用只按项目 Git tag 取版本，
// 即使描述里声明了镜像引用也不查镜像仓库。
func TestStoreAppVersionTagsBinaryUsesGitOnly(t *testing.T) {
	gitCalls := 0
	stubTagFetchers(t,
		func(*StoreAppSpec, string) (*StoreRepoTagsResult, error) {
			t.Fatal("二进制应用不应请求镜像仓库")
			return nil, nil
		},
		func(url string) (*StoreRepoTagsResult, error) {
			if strings.Compare(url, `https://cnb.cool/owner/demo`) != 0 {
				t.Fatalf("应按应用项目地址拉取 Git tag，实际 %q", url)
			}
			return &StoreRepoTagsResult{Platform: `cnb`, Source: storeTagSourceGit,
				Tags: []StoreRepoTag{{Name: `v1.9.1`}}}, nil
		}, &gitCalls)
	stubImageV2Tags(t, func(host, path string) (*StoreRepoTagsResult, error) {
		t.Fatal("二进制应用不应请求标准镜像接口")
		return nil, nil
	})
	app := cnbImageApp()
	app.Type = StoreTypeBinary
	got, err := storeAppVersionTags(app, cnbImageSpec(), StoreTypeBinary)
	if err != nil || gitCalls != 1 || strings.Compare(got.Tags[0].Name, `v1.9.1`) != 0 {
		t.Fatalf("二进制应用应取 Git tag: got=%+v err=%v calls=%d", got, err, gitCalls)
	}
}

// TestStoreAppVersionTagsRequestedTypeWins 双类型应用安装时以请求的安装类型
// 决定取数来源，主类型声明不再一票否决。
func TestStoreAppVersionTagsRequestedTypeWins(t *testing.T) {
	gitCalls := 0
	stubTagFetchers(t,
		func(*StoreAppSpec, string) (*StoreRepoTagsResult, error) {
			return &StoreRepoTagsResult{Source: storeTagSourceRegistry,
				Tags: []StoreRepoTag{{Name: `2.0.0`}}}, nil
		},
		func(string) (*StoreRepoTagsResult, error) {
			return &StoreRepoTagsResult{Source: storeTagSourceGit,
				Tags: []StoreRepoTag{{Name: `v1.9.1`}}}, nil
		}, &gitCalls)
	stubImageV2Tags(t, func(host, path string) (*StoreRepoTagsResult, error) {
		return &StoreRepoTagsResult{Source: storeTagSourceRegistry,
			Tags: []StoreRepoTag{{Name: `1.29.1`}}}, nil
	})
	// 双类型应用（主类型 docker）：请求 binary 时走 Git tag
	dual := &StoreAppSpec{
		Type:     StoreTypeDocker,
		Types:    []string{StoreTypeDocker, StoreTypeBinary},
		Channels: []StoreChannel{{Name: StoreChannelStable, Image: `docker.io/owner/app:${STORE_IMAGE_TAG}`, Default: true}},
	}
	got, err := storeAppVersionTags(cnbImageApp(), dual, StoreTypeBinary)
	if err != nil || gitCalls != 1 || strings.Compare(got.Source, storeTagSourceGit) != 0 {
		t.Fatalf("请求 binary 安装应取 Git tag: got=%+v err=%v calls=%d", got, err, gitCalls)
	}
	// 主类型 binary 的应用请求 docker 安装时走镜像标签
	binaryPrimary := &StoreAppSpec{
		Type:     StoreTypeBinary,
		Types:    []string{StoreTypeBinary, StoreTypeDocker},
		Channels: []StoreChannel{{Name: StoreChannelStable, Image: `docker.io/owner/app:${STORE_IMAGE_TAG}`, Default: true}},
	}
	got, err = storeAppVersionTags(cnbImageApp(), binaryPrimary, StoreTypeDocker)
	if err != nil || strings.Compare(got.Source, storeTagSourceRegistry) != 0 || strings.Compare(got.Tags[0].Name, `1.29.1`) != 0 {
		t.Fatalf("请求 docker 安装应取镜像标签: got=%+v err=%v", got, err)
	}
}

// TestStoreAppTagsSupportedWithoutRepoURL 没写项目地址、但镜像在 CNB 制品库时仍可拉实际镜像 tag。
func TestStoreAppTagsSupportedWithoutRepoURL(t *testing.T) {
	app := &storedata.App{Ident: `demo`, Spec: dockerCNBTagSpecTOML}
	supported, platform := storeAppTagsSupported(app)
	if !supported || strings.Compare(platform, `cnb`) != 0 {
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

	origRegistry, origV2 := storeRegistryTagFetcher, storeImageV2TagFetcher
	storeRegistryTagFetcher = func(*StoreAppSpec, string) (*StoreRepoTagsResult, error) {
		return nil, errors.New(`未配置 CNB 访问令牌（GOPANEL_CNB_TOKEN）`)
	}
	storeImageV2TagFetcher = func(string, string) (*StoreRepoTagsResult, error) {
		return nil, errors.New(`镜像仓库接口返回 HTTP 401`)
	}
	t.Cleanup(func() { storeRegistryTagFetcher, storeImageV2TagFetcher = origRegistry, origV2 })

	result, err := (&StoreService{}).AppRepoTags(app.Id, false)
	if err != nil {
		t.Fatalf("tag 拉取失败不应让接口返回错误: %v", err)
	}
	if result == nil || len(result.Tags) != 0 || !strings.Contains(result.Warning, `GOPANEL_CNB_TOKEN`) {
		t.Fatalf("应返回空列表与取数原因，实际 %+v", result)
	}
}
