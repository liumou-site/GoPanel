// store_github_release_asset_test.go GitHub Release 资产解析单测（httptest 模拟 API）。
package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestParseGitHubReleaseTarget 只识别 GitHub release 下载链接（tar.gz / deb / rpm），
// 非支持后缀的地址不进入加速链路。
func TestParseGitHubReleaseTarget(t *testing.T) {
	cases := []struct {
		raw  string
		want *githubReleaseTarget
	}{
		{
			`https://github.com/o/r/releases/download/v1.0.0/app_linux_amd64.tar.gz`,
			&githubReleaseTarget{Slug: `o/r`, Tag: `v1.0.0`, AssetName: `app_linux_amd64.tar.gz`},
		},
		{
			`https://github.com/o/r/releases/latest/download/app.tar.gz`,
			&githubReleaseTarget{Slug: `o/r`, Tag: `latest`, AssetName: `app.tar.gz`},
		},
		{
			`https://github.com/libracoder/kiri/releases/download/v0.3.2/kiri-0.3.2-1.aarch64.rpm`,
			&githubReleaseTarget{Slug: `libracoder/kiri`, Tag: `v0.3.2`, AssetName: `kiri-0.3.2-1.aarch64.rpm`},
		},
		{
			`https://github.com/libracoder/kiri/releases/download/v0.3.2/kiri_0.3.2_arm64.deb`,
			&githubReleaseTarget{Slug: `libracoder/kiri`, Tag: `v0.3.2`, AssetName: `kiri_0.3.2_arm64.deb`},
		},
		{`https://gitee.com/o/r/releases/download/v1/app.tar.gz`, nil},
		{`https://github.com/o/r/releases/download/v1/app.zip`, nil},
	}
	for _, tc := range cases {
		got := parseGitHubReleaseTarget(tc.raw)
		if tc.want == nil {
			if got != nil {
				t.Errorf("%s 不应识别为 GitHub 归档，实际 %+v", tc.raw, got)
			}
			continue
		}
		if got == nil || *got != *tc.want {
			t.Errorf("%s 解析结果 = %+v，期望 %+v", tc.raw, got, tc.want)
		}
	}
}

// TestResolveGitHubAssetURL API 命中时返回权威直链与摘要，失败时保留原 URL。
func TestResolveGitHubAssetURL(t *testing.T) {
	origin := githubAPIBase
	t.Cleanup(func() { githubAPIBase = origin })
	var seenAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = r.Header.Get(`Authorization`)
		if !strings.HasSuffix(r.URL.Path, `/releases/tags/v1.2.3`) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = fmt.Fprint(w, `{"assets":[{"name":"app_linux_amd64.tar.gz","state":"published","digest":"sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","browser_download_url":"https://github.com/o/r/releases/download/v1.2.3/app_linux_amd64.tar.gz"}]}`)
	}))
	defer srv.Close()
	githubAPIBase = srv.URL

	raw := `https://github.com/o/r/releases/download/v1.2.3/app_linux_amd64.tar.gz`
	got := resolveGitHubAssetURL(context.Background(), githubAssetRequest{RawURL: raw, Token: `test-token`})
	if !got.Resolved || strings.Compare(got.URL, raw) != 0 {
		t.Fatalf("期望解析成功，实际 %+v", got)
	}
	if strings.Compare(got.Digest, `0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef`) != 0 {
		t.Errorf("摘要解析错误: %q", got.Digest)
	}
	if strings.Compare(seenAuth, `Bearer test-token`) != 0 {
		t.Errorf("令牌应作为 Bearer 传递，实际 %q", seenAuth)
	}
	fallback := resolveGitHubAssetURL(context.Background(), githubAssetRequest{
		RawURL: `https://github.com/o/r/releases/download/other/app_linux_amd64.tar.gz`,
	})
	if fallback.Resolved || strings.Compare(fallback.URL, `https://github.com/o/r/releases/download/other/app_linux_amd64.tar.gz`) != 0 {
		t.Errorf("API 404 应回退原 URL，实际 %+v", fallback)
	}
}
