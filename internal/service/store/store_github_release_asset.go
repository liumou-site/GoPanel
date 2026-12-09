// store_github_release_asset.go GitHub 二进制资产的 API 解析。
//
// app.toml 的 [binary].url 多指向 GitHub Release 的具体资产；版本/架构占位符
// 由安装计划先替换。本文件在安装/升级任务阶段用 GitHub API 校验并取回权威
// 直链与摘要，API 失败时回退原始 URL，不阻断安装。
package service

import (
	"context"
	"encoding/json"
	"net/url"
	"path"
	"runtime"
	"strings"
)

// githubAPIBase 便于单测注入 httptest；生产固定为 GitHub REST 根地址。
var githubAPIBase = `https://api.github.com`

// githubReleaseTarget 从下载 URL 解析出的仓库、tag 与期望资产名。
type githubReleaseTarget struct {
	Slug      string
	Tag       string
	AssetName string
}

// githubAsset API 解析结果；Digest 可能为空（GitHub 并非所有资产都返回 digest）。
type githubAsset struct {
	URL      string
	Digest   string
	Resolved bool
}

// githubAssetRequest 聚合解析入参，保持函数参数不超过 3 个。
type githubAssetRequest struct {
	RawURL string
	Token  string
}

// githubReleaseAPIAsset GitHub REST assets[] 中本面板需要的字段。
type githubReleaseAPIAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Digest             string `json:"digest"`
	State              string `json:"state"`
}

// parseGitHubReleaseTarget 识别 github.com 的 release 下载链接；
// 非 GitHub 或格式不符返回 nil，调用方保持原下载行为。
func parseGitHubReleaseTarget(raw string) *githubReleaseTarget {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.EqualFold(parsed.Host, `github.com`) {
		return nil
	}
	parts := strings.Split(strings.Trim(parsed.Path, `/`), `/`)
	if len(parts) < 4 || strings.Compare(parts[0], ``) == 0 || strings.Compare(parts[1], ``) == 0 || strings.Compare(parts[2], `releases`) != 0 {
		return nil
	}
	target := &githubReleaseTarget{Slug: parts[0] + `/` + parts[1]}
	switch parts[3] {
	case `download`:
		if len(parts) < 6 {
			return nil
		}
		target.Tag = parts[4]
		target.AssetName = parts[5]
	case `latest`:
		target.Tag = `latest`
		if len(parts) >= 6 && strings.Compare(parts[4], `download`) == 0 {
			target.AssetName = path.Base(parsed.Path)
		}
	default:
		return nil
	}
	if strings.Compare(target.AssetName, ``) != 0 && !storeGithubSupportedAsset(target.AssetName) {
		return nil // 只接受面板支持的资产后缀（tar.gz / deb / rpm）
	}
	return target
}

// storeGithubSupportedAsset 报告 GitHub Release 资产后缀是否在加速链路支持范围内。
func storeGithubSupportedAsset(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, `.tar.gz`) || strings.HasSuffix(lower, `.deb`) || strings.HasSuffix(lower, `.rpm`)
}

// resolveGitHubAssetURL 调 GitHub API 取权威资产直链；
// 任何解析失败都返回原始 URL（Resolved=false），由下载层继续尝试。
func resolveGitHubAssetURL(ctx context.Context, req githubAssetRequest) githubAsset {
	fallback := githubAsset{URL: req.RawURL}
	target := parseGitHubReleaseTarget(req.RawURL)
	if target == nil {
		return fallback
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return fallback
	}
	apiURL := githubReleaseAPIURL(*target)
	if strings.Compare(apiURL, ``) == 0 {
		return fallback
	}
	data, status, err := storeReleaseHTTPGet(apiURL, req.Token)
	if err != nil || status != 200 {
		return fallback
	}
	var release struct {
		Assets []githubReleaseAPIAsset `json:"assets"`
	}
	if err = json.Unmarshal(data, &release); err != nil {
		return fallback
	}
	asset := matchGithubAsset(release.Assets, *target)
	if asset == nil || strings.Compare(strings.TrimSpace(asset.BrowserDownloadURL), ``) == 0 {
		return fallback
	}
	// 只接受 GitHub 官方下载域，避免 API 响应把下载引到未知主机。
	resolved := parseGitHubReleaseTarget(asset.BrowserDownloadURL)
	if resolved == nil || strings.Compare(resolved.Slug, target.Slug) != 0 {
		return fallback
	}
	return githubAsset{
		URL: asset.BrowserDownloadURL, Digest: normalizeGithubDigest(asset.Digest), Resolved: true,
	}
}

// githubReleaseAPIURL 生成 releases/latest 或 releases/tags/<tag> 接口地址。
func githubReleaseAPIURL(target githubReleaseTarget) string {
	base := strings.TrimRight(githubAPIBase, `/`)
	if strings.Compare(target.Tag, ``) == 0 || strings.Compare(target.Tag, `latest`) == 0 {
		return base + `/repos/` + target.Slug + `/releases/latest`
	}
	return base + `/repos/` + target.Slug + `/releases/tags/` + url.PathEscape(target.Tag)
}

// matchGithubAsset 先按原始资产名精确匹配；无名字时按当前架构/OS 猜测。
func matchGithubAsset(assets []githubReleaseAPIAsset, target githubReleaseTarget) *githubReleaseAPIAsset {
	for i := range assets {
		if strings.Compare(assets[i].Name, ``) != 0 && strings.Compare(assets[i].Name, target.AssetName) == 0 && strings.Compare(assets[i].State, `draft`) != 0 {
			return &assets[i]
		}
	}
	if strings.Compare(target.AssetName, ``) != 0 {
		return nil // 描述指定了资产名却匹配不到，交回原 URL，避免错装别的平台包
	}
	archTokens := map[string][]string{"amd64": {"x86_64", "amd64"}, "arm64": {"aarch64", "arm64"}}
	tokens := append([]string{runtime.GOARCH}, archTokens[runtime.GOARCH]...)
	for i := range assets {
		name := strings.ToLower(assets[i].Name)
		if !storeGithubSupportedAsset(name) || strings.Contains(name, `draft`) {
			continue
		}
		if strings.Contains(name, `linux`) && containsAny(name, tokens) {
			return &assets[i]
		}
	}
	return nil
}

// containsAny 报告文本是否包含任一片段。
func containsAny(text string, tokens []string) bool {
	for _, token := range tokens {
		if strings.Compare(token, ``) != 0 && strings.Contains(text, token) {
			return true
		}
	}
	return false
}

// normalizeGithubDigest 从 GitHub 的 "sha256:<hex>" 形式取出十六进制摘要。
func normalizeGithubDigest(raw string) string {
	digest := strings.TrimSpace(raw)
	if strings.HasPrefix(strings.ToLower(digest), `sha256:`) {
		digest = digest[len(`sha256:`):]
	}
	if len(digest) != 64 {
		return ``
	}
	return digest
}
