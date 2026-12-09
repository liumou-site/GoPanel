// store_release_info_fetch.go 各平台的发布元信息取数实现。
//
// CNB 走官方 SDK 的 Releases 接口（匿名走站点侧，私有仓库带令牌走 OpenAPI）；
// GitHub / Gitee 走「按 tag 取 Release」的 REST 接口。两处都遵循同一降级口径：
// 「该 tag 没有 Release」不是错误，只有网络 / 鉴权失败才返回 error。
package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"cnb.cool/cnb/sdk/go-cnb/cnb"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"
)

// fetchStoreReleaseMetaByTag 按平台取一次发布元信息
func fetchStoreReleaseMetaByTag(target *storeRepoTarget, tag string) (*storeReleaseMeta, error) {
	switch target.Platform {
	case `cnb`:
		return fetchStoreCNBReleaseMeta(target, tag)
	case `github`:
		return fetchStoreRESTReleaseMeta(storeReleaseRESTQuery{
			Tag:     tag,
			APIURL:  `https://api.github.com/repos/` + target.Slug + `/releases/tags/` + url.PathEscape(tag),
			PageURL: `https://github.com/` + target.Slug + `/releases/tag/` + tag,
			Token:   storeGitHubToken(),
		})
	case `gitee`:
		return fetchStoreRESTReleaseMeta(storeReleaseRESTQuery{
			Tag:     tag,
			APIURL:  `https://gitee.com/api/v5/repos/` + target.Slug + `/releases/tags/` + url.PathEscape(tag),
			PageURL: `https://gitee.com/` + target.Slug + `/releases/tag/` + tag,
		})
	default:
		return nil, fmt.Errorf(`暂不支持的发布平台（%s）`, target.Platform)
	}
}

// fetchStoreCNBReleaseMeta 用 SDK 拉 Releases 列表并挑出目标 tag：
// 先匿名走站点侧（公开仓库常态），失败且配置了令牌时再走 OpenAPI。
func fetchStoreCNBReleaseMeta(target *storeRepoTarget, tag string) (*storeReleaseMeta, error) {
	host := target.Host
	if strings.Compare(host, ``) == 0 {
		host = storeCNBWebHost
	}
	meta, err := storeCNBReleaseMetaVia(host, target, tag, ``)
	if err == nil {
		return meta, nil
	}
	if token := storeCNBToken(); strings.Compare(token, ``) != 0 {
		if authed, authedErr := storeCNBReleaseMetaVia(storeCNBAPIHost, target, tag, token); authedErr == nil {
			return authed, nil
		}
	}
	return nil, err
}

// storeCNBReleaseMetaVia 用指定基址与令牌请求一次 Releases 列表
func storeCNBReleaseMetaVia(base string, target *storeRepoTarget, tag, token string) (*storeReleaseMeta, error) {
	client, err := storeCNBClient(base, token)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), storeTagHTTPTimeout)
	defer cancel()
	rows, _, err := client.Releases.ListReleases(ctx, target.Slug,
		&cnb.ListReleasesOptions{Page: 1, PageSize: 100})
	if err != nil {
		return nil, fmt.Errorf(`请求 CNB Releases 接口失败: %w`, err)
	}
	releaseURL := storeCNBWebHost + `/` + target.Slug + `/-/releases`
	for _, row := range rows {
		if row == nil || strings.Compare(strings.TrimSpace(row.TagName), tag) != 0 {
			continue
		}
		return &storeReleaseMeta{
			Tag:         row.TagName,
			PublishedAt: parseStoreReleaseTime(row.UpdatedAt, row.CreatedAt),
			Prerelease:  row.Prerelease,
			Notes:       truncateStoreReleaseNotes(row.Body),
			URL:         releaseURL,
			Found:       true,
		}, nil
	}
	// 平台可读但没有该 tag 的 Release：不算错误，交给前端降级展示
	return &storeReleaseMeta{Tag: tag, URL: releaseURL}, nil
}

// storeReleaseRESTResponse GitHub / Gitee releases/tags 的公共字段（两平台同构）
type storeReleaseRESTResponse struct {
	TagName     string `json:"tag_name"`
	Body        string `json:"body"`
	Prerelease  bool   `json:"prerelease"`
	Draft       bool   `json:"draft"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
	PublishedAt string `json:"published_at"`
	HTMLURL     string `json:"html_url"`
}

// storeReleaseRESTQuery 一次「按 tag 取 Release」的请求参数。
// 收成结构体是因为四个字段总是一起出现，且位置参数里两个 URL 容易写反。
type storeReleaseRESTQuery struct {
	Tag     string // 目标标签原文
	APIURL  string // releases/tags 接口地址
	PageURL string // 降级用的发布页地址（接口没有 html_url 时使用）
	Token   string // 访问令牌（GitHub 提升限流额度；Gitee 匿名传空）
}

// fetchStoreRESTReleaseMeta 请求 GitHub / Gitee 的「按 tag 取 Release」接口。
// 404 视为「该 tag 没有 Release」（非错误）；其余非 200 视为取数失败。
func fetchStoreRESTReleaseMeta(q storeReleaseRESTQuery) (*storeReleaseMeta, error) {
	body, status, err := storeReleaseHTTPGet(q.APIURL, q.Token)
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound {
		return &storeReleaseMeta{Tag: q.Tag, URL: q.PageURL}, nil
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf(`发布接口返回 HTTP %d`, status)
	}
	var resp storeReleaseRESTResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf(`解析发布信息失败: %w`, err)
	}
	if resp.Draft {
		return &storeReleaseMeta{Tag: q.Tag, URL: q.PageURL}, nil
	}
	releaseURL := strings.TrimSpace(resp.HTMLURL)
	if strings.Compare(releaseURL, ``) == 0 {
		releaseURL = q.PageURL
	}
	return &storeReleaseMeta{
		Tag:         q.Tag,
		PublishedAt: parseStoreReleaseTime(resp.PublishedAt, resp.UpdatedAt, resp.CreatedAt),
		Prerelease:  resp.Prerelease,
		Notes:       truncateStoreReleaseNotes(resp.Body),
		URL:         releaseURL,
		Found:       true,
	}, nil
}

// storeReleaseHTTPGet 请求发布接口，返回响应体与状态码。
// 非 200 不视为调用错误（由调用方按 404 / 其他分别处理），网络层错误才返回 error。
func storeReleaseHTTPGet(target, token string) ([]byte, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), storeTagHTTPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set(`User-Agent`, `GoPanel-Store/1.0`)
	req.Header.Set(`Accept`, `application/json`)
	if token = strings.TrimSpace(token); strings.Compare(token, ``) != 0 {
		req.Header.Set(`Authorization`, `Bearer `+token)
	}
	resp, err := httpx.DefaultClient().Do(req)
	if err != nil || resp == nil {
		return nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return data, resp.StatusCode, nil
}

// parseStoreReleaseTime 依次尝试多个时间字符串，返回第一个可解析的结果
func parseStoreReleaseTime(values ...string) time.Time {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if strings.Compare(value, ``) == 0 {
			continue
		}
		if at, err := time.Parse(time.RFC3339, value); err == nil {
			return at.UTC()
		}
	}
	return time.Time{}
}
