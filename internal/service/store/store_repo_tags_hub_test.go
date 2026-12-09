// store_repo_tags_hub_test.go Docker Hub tag 查询的镜像站适配回归：
// 显式主机省略 library、带端口的 Hub 别名、以及按商店设置收敛展示数量。
package service

import (
	"errors"
	"fmt"
	"strings"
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

func TestStoreRepoTagsKeepLatestForRegistry(t *testing.T) {
	original := storeVersionTagLimit
	t.Cleanup(func() { storeVersionTagLimit = original })
	storeVersionTagLimit = func() int { return 3 }

	cases := []struct {
		name    string
		tags    []StoreRepoTag
		wantLen int
		wantSHA string
	}{
		{
			name: `latest 被上限截断时补回`,
			tags: []StoreRepoTag{
				{Name: `0.6.73-beta.20261123.1`},
				{Name: `0.6.73-beta.20261122.1`},
				{Name: `0.6.73-beta.20261120.1`},
				{Name: `latest`, SHA: `def456`},
			},
			wantLen: 4,
			wantSHA: `def456`,
		},
		{
			name: `latest 已在列表内不重复`,
			tags: []StoreRepoTag{
				{Name: `0.6.73-beta.20261123.1`},
				{Name: `0.6.73-beta.20261122.1`},
				{Name: `latest`, SHA: `def456`},
			},
			wantLen: 3,
			wantSHA: `def456`,
		},
		{
			name: `仓库未返回 latest 时补一个占位项`,
			tags: []StoreRepoTag{
				{Name: `0.6.73-beta.20261123.1`},
				{Name: `0.6.73-beta.20261122.1`},
				{Name: `0.6.73-beta.20261120.1`},
			},
			wantLen: 4,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := limitStoreRepoTags(newStoreRepoTagsResult(
				`https://docker.cnb.cool/dbxio/dbx`, `cnb`, storeTagSourceRegistry, tc.tags))
			if len(result.Tags) != tc.wantLen {
				t.Fatalf("应返回 %d 个 tag，实际 %d: %+v", tc.wantLen, len(result.Tags), result.Tags)
			}
			last := result.Tags[len(result.Tags)-1]
			if !strings.EqualFold(last.Name, `latest`) {
				t.Fatalf("末位应为 latest，实际 %q", last.Name)
			}
			if strings.Compare(tc.wantSHA, ``) != 0 && strings.Compare(last.SHA, tc.wantSHA) != 0 {
				t.Fatalf("latest 应保留原 sha %q，实际 %q", tc.wantSHA, last.SHA)
			}
		})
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
		if got := storeImageV2BaseURL(host); strings.Compare(got, `https://registry-1.docker.io`) != 0 {
			t.Errorf("storeImageV2BaseURL(%q) = %q, want registry-1.docker.io", host, got)
		}
	}
	for _, host := range []string{`docker.cnb.cool`, `ghcr.io`, `registry.example.com:5000`} {
		if storeIsDockerHubHost(host) {
			t.Errorf("%q 不应识别为 Docker Hub", host)
		}
		if got := storeImageV2BaseURL(host); strings.Compare(got, `https://`+host) != 0 {
			t.Errorf("非 Hub 仓库基址应保持原样: %q → %q", host, got)
		}
	}
}

func TestStoreImageHubMirrorBaseURLNormalized(t *testing.T) {
	original, originalAuto := storeImagePanelPool, storeImageAutoMirrorHosts
	t.Cleanup(func() { storeImagePanelPool, storeImageAutoMirrorHosts = original, originalAuto })
	// 自动站点置空：本用例只校验面板镜像池值的整形
	storeImageAutoMirrorHosts = func() []string { return nil }
	storeImagePanelPool = func() ([]string, bool) {
		return []string{`  https://docker.1ms.run/  `}, true
	}

	if got := hubMirrorBase(`docker.io`); strings.Compare(got, `https://docker.1ms.run`) != 0 {
		t.Fatalf("镜像站基址 = %q, want https://docker.1ms.run", got)
	}
	if got := hubMirrorBase(`docker.io:443`); strings.Compare(got, `https://docker.1ms.run`) != 0 {
		t.Fatalf("带端口的 Hub 也应走镜像站: %q", got)
	}
	if got := hubMirrorBase(`ghcr.io`); strings.Compare(got, ``) != 0 {
		t.Fatalf("非 Hub 仓库不应走面板镜像站: %q", got)
	}
}

func TestStoreAppImageTagsDockerHubLibraryPath(t *testing.T) {
	origRegistry, origV2, origPool := storeRegistryTagFetcher, storeImageV2TagFetcher, storeImagePanelPool
	origAuto := storeImageAutoMirrorHosts
	t.Cleanup(func() {
		storeRegistryTagFetcher, storeImageV2TagFetcher, storeImagePanelPool = origRegistry, origV2, origPool
		storeImageAutoMirrorHosts = origAuto
	})
	// 自动站点置空：避免单测触碰 KV / 加速源上游
	storeImageAutoMirrorHosts = func() []string { return nil }
	storeRegistryTagFetcher = func(*StoreAppSpec, string) (*StoreRepoTagsResult, error) {
		return nil, errors.New(`非 CNB 制品库`)
	}
	storeImagePanelPool = func() ([]string, bool) { return []string{`docker.1ms.run`}, true }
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
	if strings.Compare(gotHost, `docker.io`) != 0 || strings.Compare(gotPath, `library/nginx`) != 0 {
		t.Fatalf("Docker Hub 路径应补 library: host=%q path=%q", gotHost, gotPath)
	}
	if base := hubMirrorBase(gotHost); strings.Compare(base, `https://docker.1ms.run`) != 0 {
		t.Fatalf("应使用面板镜像站查询 tag: %q", base)
	}
}
