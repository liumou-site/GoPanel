// store_repo_tags_image_test.go 标准镜像仓库 v2 取数：挑战参数解析、Docker Hub
// 基址换算、tags/list 响应解析与来源标注，以及国内网络适配——Docker Hub 优先经
// 面板镜像站查询、失败回落直连，CNB 等国内平台始终直连。
package service

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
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
		if got := storeImageV2BaseURL(tc.host); strings.Compare(got, tc.want) != 0 {
			t.Fatalf("storeImageV2BaseURL(%q) = %q，期望 %q", tc.host, got, tc.want)
		}
	}
}

// TestParseStoreImageV2Challenge CNB 制品库 401 返回的 WWW-Authenticate 挑战
// 应完整还原 realm / service / scope。
func TestParseStoreImageV2Challenge(t *testing.T) {
	header := `Bearer realm="https://docker.cnb.cool/service/token",service="cnb-registry",scope="repository:liumou_site/gofix/gofix:pull"`
	challenge := parseStoreImageV2Challenge(header)
	if strings.Compare(challenge.Realm, `https://docker.cnb.cool/service/token`) != 0 {
		t.Fatalf("realm 解析不符: %q", challenge.Realm)
	}
	if strings.Compare(challenge.Service, `cnb-registry`) != 0 {
		t.Fatalf("service 解析不符: %q", challenge.Service)
	}
	if strings.Compare(challenge.Scope, `repository:liumou_site/gofix/gofix:pull`) != 0 {
		t.Fatalf("scope 解析不符: %q", challenge.Scope)
	}
	// 缺 realm 的挑战不可识别
	if challenge := parseStoreImageV2Challenge(`Bearer service="cnb-registry"`); strings.Compare(challenge.Realm, ``) != 0 {
		t.Fatalf("缺 realm 不应解析出 realm: %q", challenge.Realm)
	}
}

// parseStoreImageV2Result 单页响应 → 结果（测试用：单页解析 + 收口两步组合）。
func parseStoreImageV2Result(host, path string, body []byte) (*StoreRepoTagsResult, error) {
	names, _, err := parseStoreImageV2Page(body, ``)
	if err != nil {
		return nil, err
	}
	return newStoreImageV2Result(host, path, names), nil
}

// hubMirrorBase 首个加速站点基址（测试用：等价于多候选里的第一项）。
func hubMirrorBase(host string) string {
	if bases := storeImageHubMirrorBases(host); len(bases) > 0 {
		return bases[0]
	}
	return ``
}

// TestParseStoreImageV2Tags tags/list 响应统一为版本列表：排序 + 来源标注
// （CNB 制品库标 cnb，其它镜像源标 registry）。
func TestParseStoreImageV2Tags(t *testing.T) {
	body := []byte(`{"name":"2122526412001230848/gofix","tags":["latest","0.1.12",""]}`)
	result, err := parseStoreImageV2Result(`docker.cnb.cool`, `liumou_site/gofix/gofix`, body)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if strings.Compare(result.Platform, `cnb`) != 0 || strings.Compare(result.Source, storeTagSourceRegistry) != 0 {
		t.Fatalf("来源标注不符: %+v", result)
	}
	// 版本形 tag 排前、滚动标签靠后，空 tag 被过滤
	if len(result.Tags) != 2 || strings.Compare(result.Tags[0].Name, `0.1.12`) != 0 || strings.Compare(result.Tags[1].Name, `latest`) != 0 {
		t.Fatalf("tag 排序不符: %+v", result.Tags)
	}
	// 非 CNB 镜像源标 registry
	result, err = parseStoreImageV2Result(`registry-1.docker.io`, `library/mysql`, []byte(`{"tags":["8.4","latest"]}`))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if strings.Compare(result.Platform, `registry`) != 0 {
		t.Fatalf("Docker Hub 来源应标 registry: %q", result.Platform)
	}
	// 非法 JSON 报错
	if _, err = parseStoreImageV2Result(`docker.cnb.cool`, `x`, []byte(`not-json`)); err == nil {
		t.Fatal("非法响应应报错")
	}
}

// TestStoreIsDockerHubHost Docker Hub 域名判定：官方域名及别名都算，镜像站 /
// CNB 制品库等其它仓库不算。
func TestStoreIsDockerHubHost(t *testing.T) {
	for _, host := range []string{`docker.io`, `index.docker.io`, `registry-1.docker.io`, `registry.docker.io`, `Docker.IO`} {
		if !storeIsDockerHubHost(host) {
			t.Fatalf("%q 应判定为 Docker Hub", host)
		}
	}
	for _, host := range []string{`docker.cnb.cool`, `ghcr.io`, `docker.1ms.run`, ``} {
		if storeIsDockerHubHost(host) {
			t.Fatalf("%q 不应判定为 Docker Hub", host)
		}
	}
}

// TestStoreImageHubMirrorBaseURL 镜像站基址只对 Docker Hub 生效：面板配置了
// 镜像站时 Hub 走镜像站，CNB 等国内平台及其它仓库直连（返回空）；未配置时为空。
// 值按「主机[:端口]」整形：裁剪空白、保留端口。
func TestStoreImageHubMirrorBaseURL(t *testing.T) {
	orig, origAuto := storeImagePanelPool, storeImageAutoMirrorHosts
	t.Cleanup(func() { storeImagePanelPool, storeImageAutoMirrorHosts = orig, origAuto })
	// 兜底站点置空：本用例只校验面板镜像池的整形与适用范围
	storeImageAutoMirrorHosts = func() []string { return nil }
	storeImagePanelPool = func() ([]string, bool) { return []string{`docker.1ms.run`}, true }
	if got := hubMirrorBase(`docker.io`); strings.Compare(got, `https://docker.1ms.run`) != 0 {
		t.Fatalf("Docker Hub 应返回镜像站基址: %q", got)
	}
	if got := hubMirrorBase(`docker.cnb.cool`); strings.Compare(got, ``) != 0 {
		t.Fatalf("CNB 制品库应直连（不走镜像站）: %q", got)
	}
	if got := hubMirrorBase(`ghcr.io`); strings.Compare(got, ``) != 0 {
		t.Fatalf("GHCR 不在镜像站代理范围: %q", got)
	}
	storeImagePanelPool = func() ([]string, bool) { return []string{` docker.1ms.run:8443 `}, true }
	if got := hubMirrorBase(`registry-1.docker.io`); strings.Compare(got, `https://docker.1ms.run:8443`) != 0 {
		t.Fatalf("镜像池值应裁剪空白并保留端口: %q", got)
	}
	storeImagePanelPool = func() ([]string, bool) { return nil, false }
	if got := hubMirrorBase(`docker.io`); strings.Compare(got, ``) != 0 {
		t.Fatalf("未配置镜像站应返回空: %q", got)
	}
}

// TestFetchStoreImageV2TagsMirrorFirst 取数编排：Docker Hub 配置镜像站时镜像站
// 优先、失败回落直连，两侧都失败合并原因；CNB 只直连自身域名，不受镜像站影响。
func TestFetchStoreImageV2TagsMirrorFirst(t *testing.T) {
	origPool, origAuto, origPriority := storeImagePanelPool, storeImageAutoMirrorHosts, storeHubTagPriority
	origFrom := storeImageV2From
	t.Cleanup(func() {
		storeImagePanelPool, storeImageAutoMirrorHosts = origPool, origAuto
		storeHubTagPriority, storeImageV2From = origPriority, origFrom
	})
	storeImagePanelPool = func() ([]string, bool) { return []string{`docker.1ms.run`}, true }
	// 兜底加速站点置空 + 默认优先方式：本用例校验「镜像站优先、直连兜底」，
	// 优先方式与加速源自动站点的编排另见 store_repo_tags_priority_test.go
	storeImageAutoMirrorHosts = func() []string { return nil }
	storeHubTagPriority = func() string { return settingsdata.DefaultStoreHubTagPriority }

	// 镜像站命中：不再发起直连
	var bases []string
	storeImageV2From = func(base, _, _ string) (*StoreRepoTagsResult, error) {
		bases = append(bases, base)
		if strings.Compare(base, `https://docker.1ms.run`) == 0 {
			return &StoreRepoTagsResult{Tags: []StoreRepoTag{{Name: `1.27`}}}, nil
		}
		return nil, errors.New(`unreachable`)
	}
	result, err := fetchStoreImageV2Tags(`docker.io`, `library/nginx`)
	if err != nil || result == nil || len(result.Tags) != 1 {
		t.Fatalf("应取镜像站结果: result=%+v err=%v", result, err)
	}
	if len(bases) != 1 || strings.Compare(bases[0], `https://docker.1ms.run`) != 0 {
		t.Fatalf("镜像站命中时不应直连，实际请求基址: %v", bases)
	}

	// 镜像站失败回落直连：先镜像站后 registry-1.docker.io
	storeImageV2From = func(base, _, _ string) (*StoreRepoTagsResult, error) {
		bases = append(bases, base)
		if strings.Compare(base, `https://docker.1ms.run`) == 0 {
			return nil, errors.New(`镜像仓库接口返回 HTTP 500`)
		}
		return &StoreRepoTagsResult{Tags: []StoreRepoTag{{Name: `1.27`}}}, nil
	}
	bases = nil
	result, err = fetchStoreImageV2Tags(`docker.io`, `library/nginx`)
	if err != nil || result == nil || len(result.Tags) != 1 {
		t.Fatalf("镜像站失败应回落直连: result=%+v err=%v", result, err)
	}
	if len(bases) != 2 || strings.Compare(bases[0], `https://docker.1ms.run`) != 0 || strings.Compare(bases[1], `https://registry-1.docker.io`) != 0 {
		t.Fatalf("应先镜像站后直连: %v", bases)
	}

	// 两侧都失败：合并原因并点名两侧入口（用户可据此检查镜像站配置）
	storeImageV2From = func(string, string, string) (*StoreRepoTagsResult, error) {
		return nil, errors.New(`镜像仓库接口返回 HTTP 500`)
	}
	_, err = fetchStoreImageV2Tags(`docker.io`, `library/nginx`)
	if err == nil || !strings.Contains(err.Error(), `均不可用`) ||
		!strings.Contains(err.Error(), `docker.1ms.run`) || !strings.Contains(err.Error(), `registry-1.docker.io`) {
		t.Fatalf("应合并镜像站与直连的失败原因: %v", err)
	}

	// 未配置镜像池：只有直连一路，报错文案与从前一致（不带「均不可用」前缀）
	storeImagePanelPool = func() ([]string, bool) { return nil, false }
	_, err = fetchStoreImageV2Tags(`docker.io`, `library/nginx`)
	if err == nil || !strings.Contains(err.Error(), `HTTP 500`) || strings.Contains(err.Error(), `均不可用`) {
		t.Fatalf("未配置镜像站应原样透出直连错误: %v", err)
	}

	// CNB 制品库：只直连自身域名（国内平台不走镜像站）
	bases = nil
	storeImageV2From = func(base, _, _ string) (*StoreRepoTagsResult, error) {
		bases = append(bases, base)
		return nil, errors.New(`镜像仓库接口返回 HTTP 401`)
	}
	_, err = fetchStoreImageV2Tags(`docker.cnb.cool`, `liumou_site/gofix/gofix`)
	if err == nil || !strings.Contains(err.Error(), `HTTP 401`) {
		t.Fatalf("CNB 失败应原样报错: %v", err)
	}
	if len(bases) != 1 || strings.Compare(bases[0], `https://docker.cnb.cool`) != 0 {
		t.Fatalf("CNB 应只直连自身域名: %v", bases)
	}

	// GHCR 等其它仓库：镜像池已配置也不适用（镜像站只代理 Docker Hub），只直连
	bases = nil
	storeImagePanelPool = func() ([]string, bool) { return []string{`docker.1ms.run`}, true }
	_, err = fetchStoreImageV2Tags(`ghcr.io`, `user/app`)
	if err == nil || !strings.Contains(err.Error(), `HTTP 401`) {
		t.Fatalf("GHCR 失败应原样报错: %v", err)
	}
	if len(bases) != 1 || strings.Compare(bases[0], `https://ghcr.io`) != 0 {
		t.Fatalf("GHCR 应只直连自身域名: %v", bases)
	}
}

// TestFetchStoreImageV2TagsFrom 指定基址的一次取数（镜像站形态）：匿名 200 直接
// 解析；401 挑战换令牌后重试（镜像站把 realm 指回自身时同样走通）；结果仍按
// 归属仓库 docker.io 标注——镜像站只是传输通道。
func TestFetchStoreImageV2TagsFrom(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case `/token`:
			w.Header().Set(`Content-Type`, `application/json`)
			_, _ = w.Write([]byte(`{"token":"tok-1"}`))
		case `/v2/library/nginx/tags/list`:
			if strings.Compare(r.Header.Get(`Authorization`), `Bearer tok-1`) != 0 {
				// 镜像站常见的匿名首访形态：401 + 指回自身的令牌挑战
				w.Header().Set(`WWW-Authenticate`, `Bearer realm="`+server.URL+`/token",service="registry.docker.io",scope="repository:library/nginx:pull"`)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set(`Content-Type`, `application/json`)
			_, _ = w.Write([]byte(`{"name":"library/nginx","tags":["1.27","latest"]}`))
		default:
			t.Errorf("意外请求: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	// 匿名 200：镜像站对公开镜像免挑战放行（docker.1ms.run 实测形态）
	anon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Compare(r.URL.Path, `/v2/library/nginx/tags/list`) != 0 || strings.Compare(r.URL.RawQuery, fmt.Sprintf(`n=%d`, storeImageV2PageSize)) != 0 {
			t.Errorf("请求形态不符: %s?%s", r.URL.Path, r.URL.RawQuery)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set(`Content-Type`, `application/json`)
		_, _ = w.Write([]byte(`{"name":"library/nginx","tags":["1.27"]}`))
	}))
	defer anon.Close()
	result, err := fetchStoreImageV2TagsFrom(anon.URL, `docker.io`, `library/nginx`)
	if err != nil {
		t.Fatalf("匿名 200 应直接解析: %v", err)
	}
	if strings.Compare(result.Platform, `registry`) != 0 || strings.Compare(result.RepoURL, `https://docker.io/library/nginx`) != 0 || len(result.Tags) != 1 {
		t.Fatalf("结果应按归属仓库 docker.io 标注: %+v", result)
	}

	// 401 挑战：换令牌后重试成功
	result, err = fetchStoreImageV2TagsFrom(server.URL, `docker.io`, `library/nginx`)
	if err != nil {
		t.Fatalf("挑战换令牌后应成功: %v", err)
	}
	if len(result.Tags) != 2 {
		t.Fatalf("tag 解析不符: %+v", result.Tags)
	}

	// 404（仓库不存在）：非认证问题原样报错，不发起换令牌请求
	notFound := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Compare(r.URL.Path, `/token`) == 0 {
			t.Error("404 不应发起换令牌请求")
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer notFound.Close()
	_, err = fetchStoreImageV2TagsFrom(notFound.URL, `docker.io`, `library/not-exist`)
	if err == nil || !strings.Contains(err.Error(), `HTTP 404`) {
		t.Fatalf("404 应原样报错: %v", err)
	}

	// Basic 挑战（部分镜像站的 401 形态，如 docker.aityp.com）：无法按 Bearer
	// 换令牌，报错指向令牌获取，由编排层回落直连
	basic := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(`WWW-Authenticate`, `Basic realm="Authorization Required"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer basic.Close()
	_, err = fetchStoreImageV2TagsFrom(basic.URL, `docker.io`, `library/nginx`)
	if err == nil || !strings.Contains(err.Error(), `获取镜像仓库访问令牌失败`) {
		t.Fatalf("Basic 挑战应报令牌获取失败: %v", err)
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
	if err != nil || len(got.Tags) != 1 || strings.Compare(got.Tags[0].Name, `0.1.12`) != 0 {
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

// TestStoreAppImageTagsHubImageRouting Docker Hub 镜像的引用路由：单段引用
// （官方镜像）补 library 命名空间，两段无域名引用按 Hub 命名空间处理；仓库里
// 暂无 tag 时按镜像聚合原因。
func TestStoreAppImageTagsHubImageRouting(t *testing.T) {
	origV2 := storeImageV2TagFetcher
	t.Cleanup(func() { storeImageV2TagFetcher = origV2 })

	// 单段 / 两段引用都路由到 docker.io；镜像站适配在 fetcher 内部完成
	var got []string
	storeImageV2TagFetcher = func(host, path string) (*StoreRepoTagsResult, error) {
		got = append(got, host+`/`+path)
		return &StoreRepoTagsResult{Platform: `registry`, Source: storeTagSourceRegistry,
			Tags: []StoreRepoTag{{Name: `1.27`}}}, nil
	}
	spec := &StoreAppSpec{Channels: []StoreChannel{{Image: `nginx:1.27`}, {Image: `user/app`}}}
	gotResult, err := storeAppImageTags(spec, ``)
	if err != nil || gotResult == nil || len(gotResult.Tags) != 1 {
		t.Fatalf("Hub 镜像应取到 tag: got=%+v err=%v", gotResult, err)
	}
	if len(got) != 1 || strings.Compare(got[0], `docker.io/library/nginx`) != 0 {
		t.Fatalf("首个镜像（官方镜像补 library）应路由到 docker.io，实际: %v", got)
	}

	// 命中首个镜像后不再查后续镜像（首个成功即返回）
	if len(got) != 1 {
		t.Fatalf("首个镜像命中后不应继续查询: %v", got)
	}

	// 仓库暂无 tag：按镜像聚合原因（不再拿 Git tag 顶替）
	storeImageV2TagFetcher = func(string, string) (*StoreRepoTagsResult, error) {
		return &StoreRepoTagsResult{Platform: `registry`, Tags: []StoreRepoTag{}}, nil
	}
	_, err = storeAppImageTags(spec, ``)
	if err == nil || !strings.Contains(err.Error(), `暂无可用 tag`) || !strings.Contains(err.Error(), `nginx:1.27`) {
		t.Fatalf("空 tag 列表应按镜像给出原因: %v", err)
	}
}
