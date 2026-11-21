// store_repo_tags_image_test.go 标准镜像仓库 v2 取数：挑战参数解析、Docker Hub
// 基址换算、tags/list 响应解析与来源标注。
package service

import (
	"errors"
	"strings"
	"testing"
)

// TestStoreImageV2BaseURL Docker Hub 的 v2 接口走 registry-1.docker.io，
// 其余仓库（含 CNB 制品库）直接用自身域名。
func TestStoreImageV2BaseURL(t *testing.T) {
	cases := []struct{ host, want string }{
		{`docker.io`, `https://registry-1.docker.io`},
		{`index.docker.io`, `https://registry-1.docker.io`},
		{`docker.cnb.cool`, `https://docker.cnb.cool`},
		{`ghcr.io`, `https://ghcr.io`},
		{`reg.example.com:5000`, `https://reg.example.com:5000`},
	}
	for _, tc := range cases {
		if got := storeImageV2BaseURL(tc.host); got != tc.want {
			t.Fatalf("storeImageV2BaseURL(%q) = %q，期望 %q", tc.host, got, tc.want)
		}
	}
}

// TestParseStoreImageV2Challenge CNB 制品库 401 返回的 WWW-Authenticate 挑战
// 应完整还原 realm / service / scope。
func TestParseStoreImageV2Challenge(t *testing.T) {
	header := `Bearer realm="https://docker.cnb.cool/service/token",service="cnb-registry",scope="repository:liumou_site/gofix/gofix:pull"`
	challenge := parseStoreImageV2Challenge(header)
	if challenge.Realm != `https://docker.cnb.cool/service/token` {
		t.Fatalf("realm 解析不符: %q", challenge.Realm)
	}
	if challenge.Service != `cnb-registry` {
		t.Fatalf("service 解析不符: %q", challenge.Service)
	}
	if challenge.Scope != `repository:liumou_site/gofix/gofix:pull` {
		t.Fatalf("scope 解析不符: %q", challenge.Scope)
	}
	// 缺 realm 的挑战不可识别
	if challenge := parseStoreImageV2Challenge(`Bearer service="cnb-registry"`); challenge.Realm != `` {
		t.Fatalf("缺 realm 不应解析出 realm: %q", challenge.Realm)
	}
}

// TestParseStoreImageV2Tags tags/list 响应统一为版本列表：排序 + 来源标注
// （CNB 制品库标 cnb，其它镜像源标 registry）。
func TestParseStoreImageV2Tags(t *testing.T) {
	body := []byte(`{"name":"2122526412001230848/gofix","tags":["latest","0.1.12",""]}`)
	result, err := parseStoreImageV2Tags(`docker.cnb.cool`, `liumou_site/gofix/gofix`, body)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if result.Platform != `cnb` || result.Source != storeTagSourceRegistry {
		t.Fatalf("来源标注不符: %+v", result)
	}
	// 版本形 tag 排前、滚动标签靠后，空 tag 被过滤
	if len(result.Tags) != 2 || result.Tags[0].Name != `0.1.12` || result.Tags[1].Name != `latest` {
		t.Fatalf("tag 排序不符: %+v", result.Tags)
	}
	// 非 CNB 镜像源标 registry
	result, err = parseStoreImageV2Tags(`registry-1.docker.io`, `library/mysql`, []byte(`{"tags":["8.4","latest"]}`))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if result.Platform != `registry` {
		t.Fatalf("Docker Hub 来源应标 registry: %q", result.Platform)
	}
	// 非法 JSON 报错
	if _, err = parseStoreImageV2Tags(`docker.cnb.cool`, `x`, []byte(`not-json`)); err == nil {
		t.Fatal("非法响应应报错")
	}
}

// TestStoreAppImageTagsPrefersOpenAPI CNB 制品库镜像 OpenAPI 命中时不再走标准 v2。
func TestStoreAppImageTagsPrefersOpenAPI(t *testing.T) {
	origRegistry, origV2 := storeRegistryTagFetcher, storeImageV2TagFetcher
	t.Cleanup(func() { storeRegistryTagFetcher, storeImageV2TagFetcher = origRegistry, origV2 })
	storeRegistryTagFetcher = func(*StoreAppSpec, string) (*StoreRepoTagsResult, error) {
		return &StoreRepoTagsResult{Platform: `cnb`, Source: storeTagSourceRegistry,
			Tags: []StoreRepoTag{{Name: `0.1.12`}}}, nil
	}
	storeImageV2TagFetcher = func(string, string) (*StoreRepoTagsResult, error) {
		t.Fatal("OpenAPI 命中时不应请求标准 v2 接口")
		return nil, errors.New(`unreachable`)
	}
	spec := &StoreAppSpec{Channels: []StoreChannel{{Image: `docker.cnb.cool/liumou_site/gofix/gofix:0.1.12`}}}
	got, err := storeAppImageTags(spec, `liumou_site/GoFix`)
	if err != nil || len(got.Tags) != 1 || got.Tags[0].Name != `0.1.12` {
		t.Fatalf("应取 OpenAPI 结果: got=%+v err=%v", got, err)
	}
}

// TestStoreAppImageTagsAggregatesReasons 全部镜像源都不可用时聚合各侧原因，
// 并保留未配置令牌等可操作提示。
func TestStoreAppImageTagsAggregatesReasons(t *testing.T) {
	origRegistry, origV2 := storeRegistryTagFetcher, storeImageV2TagFetcher
	t.Cleanup(func() { storeRegistryTagFetcher, storeImageV2TagFetcher = origRegistry, origV2 })
	storeRegistryTagFetcher = func(*StoreAppSpec, string) (*StoreRepoTagsResult, error) {
		return nil, errors.New(`未配置 CNB 访问令牌（GOPANEL_CNB_TOKEN）`)
	}
	storeImageV2TagFetcher = func(host, path string) (*StoreRepoTagsResult, error) {
		return nil, errors.New(`镜像仓库接口返回 HTTP 401`)
	}
	spec := &StoreAppSpec{Channels: []StoreChannel{{Image: `docker.cnb.cool/liumou_site/gofix/gofix:0.1.12`}}}
	_, err := storeAppImageTags(spec, `liumou_site/GoFix`)
	if err == nil {
		t.Fatal("全部镜像源不可用时应报错")
	}
	if !strings.Contains(err.Error(), `GOPANEL_CNB_TOKEN`) || !strings.Contains(err.Error(), `HTTP 401`) {
		t.Fatalf("应聚合两侧原因，实际: %v", err)
	}
	// 未声明可识别镜像时给出明确原因
	_, err = storeAppImageTags(&StoreAppSpec{Ident: `demo`}, ``)
	if err == nil || !strings.Contains(err.Error(), `未声明可识别的镜像引用`) {
		t.Fatalf("无镜像引用应明确报错，实际: %v", err)
	}
}
