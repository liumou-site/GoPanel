// store_repo_tags_test.go 开源项目 tag 拉取：项目地址解析、tag 排序与规范校验。
package service

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseStoreRepoTarget(t *testing.T) {
	cases := []struct {
		name     string
		url      string
		platform string
		slug     string
		apiURL   string
		wantErr  bool
	}{
		{name: "github 带协议", url: "https://github.com/gohugoio/hugo", platform: "github", slug: "gohugoio/hugo", apiURL: "https://api.github.com/repos/gohugoio/hugo/tags?per_page=100"},
		{name: "github 裸地址", url: "github.com/owner/repo", platform: "github", slug: "owner/repo", apiURL: "https://api.github.com/repos/owner/repo/tags?per_page=100"},
		{name: "github .git 后缀", url: "https://github.com/owner/repo.git", platform: "github", slug: "owner/repo", apiURL: "https://api.github.com/repos/owner/repo/tags?per_page=100"},
		{name: "github 大写域名", url: "HTTPS://GITHUB.COM/owner/repo/", platform: "github", slug: "owner/repo", apiURL: "https://api.github.com/repos/owner/repo/tags?per_page=100"},
		{name: "gitee 带协议", url: "https://gitee.com/owner/repo", platform: "gitee", slug: "owner/repo", apiURL: "https://gitee.com/api/v5/repos/owner/repo/tags?per_page=100"},
		{name: "gitee .git 后缀", url: "gitee.com/owner/repo.git/", platform: "gitee", slug: "owner/repo", apiURL: "https://gitee.com/api/v5/repos/owner/repo/tags?per_page=100"},
		{name: "cnb 两级", url: "https://cnb.cool/owner/repo", platform: "cnb", slug: "owner/repo", apiURL: "https://cnb.cool/owner/repo/-/git/tags"},
		{name: "cnb 三级 namespace", url: "https://cnb.cool/liumou_site/Panel/PanelStore", platform: "cnb", slug: "liumou_site/Panel/PanelStore", apiURL: "https://cnb.cool/liumou_site/Panel/PanelStore/-/git/tags"},
		{name: "cnb 树页地址", url: "https://cnb.cool/owner/repo/-/tree/master", platform: "cnb", slug: "owner/repo", apiURL: "https://cnb.cool/owner/repo/-/git/tags"},
		{name: "cnb 多级 namespace", url: "https://cnb.cool/group/sub/repo.git", platform: "cnb", slug: "group/sub/repo", apiURL: "https://cnb.cool/group/sub/repo/-/git/tags"},
		{name: "未知平台", url: "https://example.com/owner/repo", wantErr: true},
		{name: "github 缺仓库名", url: "https://github.com/owner", wantErr: true},
		{name: "空地址", url: "  ", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			target, err := parseStoreRepoTarget(tc.url)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("应解析失败，实际得到 %+v", target)
				}
				return
			}
			if err != nil {
				t.Fatalf("应解析成功: %v", err)
			}
			if strings.Compare(target.Platform, tc.platform) != 0 || strings.Compare(target.Slug, tc.slug) != 0 || strings.Compare(target.APIURL, tc.apiURL) != 0 {
				t.Fatalf("解析结果不符: platform=%s slug=%s api=%s", target.Platform, target.Slug, target.APIURL)
			}
		})
	}
}

// TestParseStoreRepoTargetHost 平台基址（CNB SDK 客户端的 BaseURL）按平台派生
func TestParseStoreRepoTargetHost(t *testing.T) {
	cases := []struct{ url, host string }{
		{url: "https://cnb.cool/owner/repo", host: "https://cnb.cool"},
		{url: "https://github.com/owner/repo", host: "https://github.com"},
		{url: "https://gitee.com/owner/repo", host: "https://gitee.com"},
	}
	for _, tc := range cases {
		target, err := parseStoreRepoTarget(tc.url)
		if err != nil {
			t.Fatalf("%s 应解析成功: %v", tc.url, err)
		}
		if strings.Compare(target.Host, tc.host) != 0 {
			t.Fatalf("%s 的平台基址应为 %s，实际 %s", tc.url, tc.host, target.Host)
		}
	}
}

// TestStoreTagHTTPGetAuthorization 令牌非空时携带 Bearer 鉴权头，空令牌不带
func TestStoreTagHTTPGetAuthorization(t *testing.T) {
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get(`Authorization`)
		_, _ = w.Write([]byte(`[]`))
	}))
	defer server.Close()

	if _, err := storeTagHTTPGet(server.URL, `gh-token-123`); err != nil {
		t.Fatalf("带令牌请求失败: %v", err)
	}
	if strings.Compare(gotAuth, `Bearer gh-token-123`) != 0 {
		t.Fatalf("应携带 Bearer 鉴权头，实际 %q", gotAuth)
	}

	gotAuth = `preset`
	if _, err := storeTagHTTPGet(server.URL, `  `); err != nil {
		t.Fatalf("空令牌请求失败: %v", err)
	}
	if strings.Compare(gotAuth, ``) != 0 {
		t.Fatalf("空令牌不应携带鉴权头，实际 %q", gotAuth)
	}
}

func TestSortStoreTags(t *testing.T) {
	tags := []StoreRepoTag{
		{Name: "dev"},          // 非版本形：排在版本形之后，保持相对顺序
		{Name: "v1.9.0"},       //
		{Name: "v1.10.0"},      // 数值比较：1.10 > 1.9
		{Name: "latest"},       //
		{Name: "v2.0.0-beta1"}, //
		{Name: "1.2.3"},        // 无 v 前缀同样识别为版本形
		{Name: "v1.2"},         //
	}
	sortStoreTags(tags)
	// 期望：版本形降序在前，非版本形（dev/latest）保持原相对顺序在后
	want := []string{"v2.0.0-beta1", "v1.10.0", "v1.9.0", "1.2.3", "v1.2", "dev", "latest"}
	for i, name := range want {
		if strings.Compare(tags[i].Name, name) != 0 {
			t.Fatalf("排序结果不符：位置 %d 应为 %s，实际 %s（全部: %v）", i, name, tags[i].Name, tags)
		}
	}
}

func TestIsStoreVersionTag(t *testing.T) {
	if !isStoreVersionTag("v1.2.3") || !isStoreVersionTag("1.2.3") || !isStoreVersionTag("V2.0") {
		t.Fatal("版本形 tag 应识别为 true")
	}
	if isStoreVersionTag("dev") || isStoreVersionTag("latest") || isStoreVersionTag("release-candidate") || isStoreVersionTag("") {
		t.Fatal("非版本形 tag 应识别为 false")
	}
}

func TestParseStoreAppOpenSource(t *testing.T) {
	base := `schema = "gopanel.store/v1"
ident = "demo"
name = "Demo"
version = "1.0.0"
`
	// 开源但缺项目地址：拒绝
	if _, err := ParseStoreApp([]byte(base + "open_source = true\n")); err == nil {
		t.Fatal("开源应用缺 repository 应解析失败")
	} else if !strings.Contains(err.Error(), "repository") {
		t.Fatalf("错误信息应提示 repository: %v", err)
	}
	// 开源 + 不受支持的平台地址：拒绝
	if _, err := ParseStoreApp([]byte(base + "open_source = true\nrepository = \"https://example.com/owner/repo\"\n")); err == nil {
		t.Fatal("开源应用项目地址平台不受支持应解析失败")
	}
	// 开源 + GitHub 地址：通过
	spec, err := ParseStoreApp([]byte(base + "open_source = true\nrepository = \"github.com/owner/repo\"\n"))
	if err != nil {
		t.Fatalf("合法开源应用应解析成功: %v", err)
	}
	if !spec.OpenSource || strings.Compare(spec.Repository, "github.com/owner/repo") != 0 {
		t.Fatalf("开源字段解析不符: %+v", spec)
	}
	// 非开源缺地址：放行（未声明开源时不强制）
	if _, err := ParseStoreApp([]byte(base)); err != nil {
		t.Fatalf("未声明开源的应用不应被校验拦截: %v", err)
	}
}
