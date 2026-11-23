// store_repo_tags_hub_test.go Docker Hub tag 查询的镜像站适配回归：
// 显式主机省略 library、带端口的 Hub 别名、以及按商店设置收敛展示数量。
package service

import (
	"errors"
	"fmt"
	"testing"
)

func TestStoreRepoTagsLimitBySettings(t *testing.T) {
	original := storeVersionTagLimit
	t.Cleanup(func() { storeVersionTagLimit = original })

	makeTags := func() []StoreRepoTag {
		tags := make([]StoreRepoTag, 0, 10)
		for i := 0; i < 10; i++ {
			tags = append(tags, StoreRepoTag{Name: fmt.Sprintf(`v1.0.%d`, i)})
		}
		return tags
	}

	cases := []struct {
		limit int
		want  int
	}{
		{limit: 3, want: 3},
		{limit: 10, want: 10},
		{limit: 0, want: 10}, // 异常配置回退到拉取上限
	}
	for _, tc := range cases {
		storeVersionTagLimit = func() int { return tc.limit }
		// 截断发生在返回前端前（快照落库存全量，改数量后立即生效）
		result := limitStoreRepoTags(newStoreRepoTagsResult(`https://example.com/repo`, `github`, storeTagSourceGit, makeTags()))
		if len(result.Tags) != tc.want {
			t.Errorf("limit=%d 应返回 %d 个 tag，实际 %d", tc.limit, tc.want, len(result.Tags))
		}
	}
	// 取数结果本身保留全量：每日同步落库要用完整列表
	storeVersionTagLimit = func() int { return 3 }
	full := newStoreRepoTagsResult(`https://example.com/repo`, `github`, storeTagSourceGit, makeTags())
	if len(full.Tags) != 10 {
		t.Fatalf("取数结果不应被截断，实际 %d 个", len(full.Tags))
	}
}

func TestStoreDockerHubHostNormalization(t *testing.T) {
	hub := []string{
		`docker.io`, `DOCKER.IO`, `docker.io:443`, `index.docker.io`,
		`registry-1.docker.io`, `registry.docker.io`, `registry.docker.io:5000`,
	}
	for _, host := range hub {
		if !storeIsDockerHubHost(host) {
			t.Errorf("%q 应识别为 Docker Hub", host)
		}
		if got := storeImageV2BaseURL(host); got != `https://registry-1.docker.io` {
			t.Errorf("storeImageV2BaseURL(%q) = %q, want registry-1.docker.io", host, got)
		}
	}
	for _, host := range []string{`docker.cnb.cool`, `ghcr.io`, `registry.example.com:5000`} {
		if storeIsDockerHubHost(host) {
			t.Errorf("%q 不应识别为 Docker Hub", host)
		}
		if got := storeImageV2BaseURL(host); got != `https://`+host {
			t.Errorf("非 Hub 仓库基址应保持原样: %q → %q", host, got)
		}
	}
}

func TestStoreImageHubMirrorBaseURLNormalized(t *testing.T) {
	original, originalAuto := storeImageMirrorHost, storeImageAutoMirrorHosts
	t.Cleanup(func() { storeImageMirrorHost, storeImageAutoMirrorHosts = original, originalAuto })
	// 自动站点置空：本用例只校验面板镜像站值的整形
	storeImageAutoMirrorHosts = func() []string { return nil }
	storeImageMirrorHost = func() string { return `  https://docker.1ms.run/  ` }

	if got := hubMirrorBase(`docker.io`); got != `https://docker.1ms.run` {
		t.Fatalf("镜像站基址 = %q, want https://docker.1ms.run", got)
	}
	if got := hubMirrorBase(`docker.io:443`); got != `https://docker.1ms.run` {
		t.Fatalf("带端口的 Hub 也应走镜像站: %q", got)
	}
	if got := hubMirrorBase(`ghcr.io`); got != `` {
		t.Fatalf("非 Hub 仓库不应走面板镜像站: %q", got)
	}
}

func TestStoreAppImageTagsDockerHubLibraryPath(t *testing.T) {
	origRegistry, origV2, origMirror := storeRegistryTagFetcher, storeImageV2TagFetcher, storeImageMirrorHost
	origAuto := storeImageAutoMirrorHosts
	t.Cleanup(func() {
		storeRegistryTagFetcher, storeImageV2TagFetcher, storeImageMirrorHost = origRegistry, origV2, origMirror
		storeImageAutoMirrorHosts = origAuto
	})
	// 自动站点置空：避免单测触碰 KV / 加速源上游
	storeImageAutoMirrorHosts = func() []string { return nil }
	storeRegistryTagFetcher = func(*StoreAppSpec, string) (*StoreRepoTagsResult, error) {
		return nil, errors.New(`非 CNB 制品库`)
	}
	storeImageMirrorHost = func() string { return `docker.1ms.run` }
	var gotHost, gotPath string
	storeImageV2TagFetcher = func(host, path string) (*StoreRepoTagsResult, error) {
		gotHost, gotPath = host, path
		return newStoreRepoTagsResult(`https://`+host+`/`+path, `registry`, storeTagSourceRegistry,
			[]StoreRepoTag{{Name: `v2.0.0`}}), nil
	}

	spec := &StoreAppSpec{
		Ident: `nginx`,
		Channels: []StoreChannel{{
			Name:  StoreChannelStable,
			Image: `docker.io/nginx:1.27`, // 显式主机但省略 library
		}},
	}
	if _, err := storeAppImageTags(spec, ``); err != nil {
		t.Fatalf("Docker Hub 镜像 tag 查询失败: %v", err)
	}
	if gotHost != `docker.io` || gotPath != `library/nginx` {
		t.Fatalf("Docker Hub 路径应补 library: host=%q path=%q", gotHost, gotPath)
	}
	if base := hubMirrorBase(gotHost); base != `https://docker.1ms.run` {
		t.Fatalf("应使用面板镜像站查询 tag: %q", base)
	}
}
