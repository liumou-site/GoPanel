// store_version_source_test.go 版本来源分流门禁：
// 容器应用只走镜像 tag，二进制应用只走源码仓库 Git tag；更新检测的类型判定
// 不得把 Docker 形态的历史安装记录误判成 binary。
package service

import (
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

func TestStoreVersionSourceType(t *testing.T) {
	dual := &StoreAppSpec{Ident: `demo`, Type: StoreTypeBinary, Types: []string{StoreTypeBinary, StoreTypeDocker}}
	singleDocker := &StoreAppSpec{Ident: `demo`, Type: StoreTypeDocker, Types: []string{StoreTypeDocker}}
	singleBinary := &StoreAppSpec{Ident: `demo`, Type: StoreTypeBinary, Types: []string{StoreTypeBinary}}

	cases := []struct {
		name      string
		spec      *StoreAppSpec
		installed *storedata.Installed
		want      string
	}{
		{name: `双类型应用记录缺类型时按 Docker`, spec: dual, installed: &storedata.Installed{Ident: `demo`}, want: StoreTypeDocker},
		{name: `双类型应用明确 binary 才走源码 tag`, spec: dual, installed: &storedata.Installed{Ident: `demo`, Type: StoreTypeBinary}, want: StoreTypeBinary},
		{name: `单类型二进制缺记录类型仍走源码 tag`, spec: singleBinary, installed: &storedata.Installed{Ident: `demo`}, want: StoreTypeBinary},
		{name: `纯 Docker 应用`, spec: singleDocker, installed: &storedata.Installed{Ident: `demo`}, want: StoreTypeDocker},
		{name: `陈旧 binary 记录但应用已不支持`, spec: singleDocker, installed: &storedata.Installed{Ident: `demo`, Type: StoreTypeBinary}, want: StoreTypeDocker},
		{name: `无描述时保守按 Docker`, spec: nil, installed: &storedata.Installed{Ident: `demo`}, want: StoreTypeDocker},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := storeVersionSourceType(nil, tc.spec, tc.installed); strings.Compare(got, tc.want) != 0 {
				t.Fatalf("storeVersionSourceType() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestStoreAppVersionTagsSourceIsolation(t *testing.T) {
	imageCalls, gitCalls := 0, 0
	origImage, origGit := storeImageTagFetcher, storeGitTagFetcher
	storeImageTagFetcher = func(*StoreAppSpec, string) (*StoreRepoTagsResult, error) {
		imageCalls++
		return &StoreRepoTagsResult{Source: storeTagSourceRegistry, Tags: []StoreRepoTag{{Name: `v1.2.3`}}}, nil
	}
	storeGitTagFetcher = func(string) (*StoreRepoTagsResult, error) {
		gitCalls++
		return &StoreRepoTagsResult{Source: storeTagSourceGit, Tags: []StoreRepoTag{{Name: `v9.9.9`}}}, nil
	}
	t.Cleanup(func() { storeImageTagFetcher, storeGitTagFetcher = origImage, origGit })

	app := versionTagApp()
	if _, err := storeAppVersionTags(app, &StoreAppSpec{Ident: `demo`, Type: StoreTypeDocker, Types: []string{StoreTypeDocker}}, StoreTypeDocker); err != nil {
		t.Fatalf("容器应用取镜像 tag 失败: %v", err)
	}
	if imageCalls != 1 || gitCalls != 0 {
		t.Fatalf("容器应用不得读取源码 Git tag: image=%d git=%d", imageCalls, gitCalls)
	}

	if _, err := storeAppVersionTags(app, &StoreAppSpec{Ident: `demo`, Type: StoreTypeBinary, Types: []string{StoreTypeBinary}}, StoreTypeBinary); err != nil {
		t.Fatalf("二进制应用取源码 tag 失败: %v", err)
	}
	if imageCalls != 1 || gitCalls != 1 {
		t.Fatalf("二进制应用应只读取源码 Git tag: image=%d git=%d", imageCalls, gitCalls)
	}
}

func TestStoreAppTagCacheKeyNormalized(t *testing.T) {
	app := versionTagApp()
	spec := &StoreAppSpec{Ident: `demo`, Type: StoreTypeDocker, Types: []string{StoreTypeDocker}}
	calls := stubImageTagsWithCounter(t, func(n int) (*StoreRepoTagsResult, error) {
		return &StoreRepoTagsResult{Source: storeTagSourceRegistry, Tags: []StoreRepoTag{{Name: `v1.2.3`}}}, nil
	})

	// 请求误传 binary：应用只声明 docker，取数与缓存键都按 docker 归一化
	if _, err := storeAppVersionTagsCached(app, spec, StoreTypeBinary); err != nil {
		t.Fatalf("取数失败: %v", err)
	}
	if _, err := storeAppVersionTagsCached(app, spec, StoreTypeDocker); err != nil {
		t.Fatalf("归一化键应命中缓存: %v", err)
	}
	if *calls != 1 {
		t.Fatalf("归一化后应共享同一缓存条目: calls=%d", *calls)
	}
	// 清理方传原始 binary 类型也应命中同一键
	clearStoreAppTagCache(app, StoreTypeBinary)
	if _, err := storeAppVersionTagsCached(app, spec, StoreTypeDocker); err != nil {
		t.Fatalf("清缓存后重新取数失败: %v", err)
	}
	if *calls != 2 {
		t.Fatalf("clearStoreAppTagCache 应清掉归一化键: calls=%d", *calls)
	}
}
