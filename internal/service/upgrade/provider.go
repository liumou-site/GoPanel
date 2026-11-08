// provider.go 版本检测数据源：仅 CNB 平台 Releases 接口。
//
// HTTP 交互走官方 SDK（cnb.cool/cnb/sdk/go-cnb），按仓库可见性选择基址
// （同一平台、同一数据）：
//
//  1. 站点侧 Releases 接口（WebHost）：公开仓库匿名可读，默认路径；
//     —— OpenAPI（api.cnb.cool）匿名一律 401，公开仓库只能走站点侧；
//  2. CNB OpenAPI Releases（APIHost）：私有仓库的唯一路径，需配置访问令牌。
//
// SDK 写死的 Accept（vnd.cnb.api+json）在站点侧匿名不认，由 acceptJSON
// 统一改写为 application/json。检测结果按更新通道（stable / dev）筛选，
// 见 parseReleaseAPIResponse。
package upgrade

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"cnb.cool/cnb/sdk/go-cnb/cnb"
)

// httpClient 版本检测与下载共用的 HTTP 客户端（下载走各自的超时设置）
var httpClient = &http.Client{Timeout: 15 * time.Second}

// ReleaseInfo 一次版本检测的结果
type ReleaseInfo struct {
	Version string // 版本号（不含 v 前缀，如 5.4.0）
	Body    string // 发布说明（Releases API 才有）
}

// Endpoints 版本检测用到的仓库地址（可按镜像/私有部署覆盖）
type Endpoints struct {
	// RepoSlug CNB 仓库标识，如 liumou178/GoPanel
	RepoSlug string
	// WebHost 站点地址，如 https://cnb.cool
	WebHost string
	// APIHost 开放接口地址，如 https://api.cnb.cool
	APIHost string
}

// ReleaseURL 发布页面地址
func (e Endpoints) ReleaseURL() string {
	return strings.TrimRight(e.WebHost, `/`) + `/` + e.RepoSlug + `/-/releases`
}

// DownloadBaseURL 发布附件下载目录前缀（不带尾斜杠，升级包按 `<目录>/<标签>/<附件名>` 组织）。
// 必须保持无尾斜杠：调用方统一以 `/` 接续标签与附件名，尾斜杠会拼出
// `download//dev/...` 这类双斜杠路径，CNB 对其直接返回 HTTP 400（2026-10-01 线上实测）。
func (e Endpoints) DownloadBaseURL() string {
	return e.ReleaseURL() + `/download`
}

// DownloadURL 指定版本的发布附件下载地址
func (e Endpoints) DownloadURL(tag, assetName string) string {
	return e.DownloadBaseURL() + `/` + tag + `/` + assetName
}

// releaseAPIURL CNB OpenAPI 的 Releases 接口地址（需要访问令牌）
func (e Endpoints) releaseAPIURL() string {
	return strings.TrimRight(e.APIHost, `/`) + `/` + e.RepoSlug + `/-/releases`
}

// publicReleaseAPIURL 站点侧 Releases 接口地址（公开仓库无需认证即可读取，
// 返回与 OpenAPI 同构的 JSON；私有仓库会返回 404）
func (e Endpoints) publicReleaseAPIURL() string {
	return e.ReleaseURL()
}

// apiRelease Releases 接口的单条发布信息
type apiRelease struct {
	TagName    string     `json:"tag_name"`   // 原始版本标签（含 v 前缀，如 v5.4.0）
	Body       string     `json:"body"`       // 发布说明原文
	Prerelease bool       `json:"prerelease"` // 是否预发布版本
	Draft      bool       `json:"draft"`      // 是否草稿（仅维护者可见，任何通道都不作为更新来源）
	CreatedAt  string     `json:"created_at"` // 版本创建时间（RFC3339）；dev 线只覆盖附件时会停在上次创建时间，仅作兜底
	UpdatedAt  string     `json:"updated_at"` // 版本更新时间（RFC3339）
	Assets     []apiAsset `json:"assets"`     // 发布附件清单
}

// apiAsset Releases 接口的单个发布附件信息
type apiAsset struct {
	Name      string `json:"name"`       // 附件名（如 GoPanel-linux-amd64.tar.gz）
	UpdatedAt string `json:"updated_at"` // 附件最后上传时间（RFC3339）——dev 线每次 push 覆盖同名附件时此值才更新
	CreatedAt string `json:"created_at"` // 附件首次上传时间（RFC3339）
}

// fetchReleaseByAPI 通过 CNB Releases API 获取最新版本与发布说明（按通道筛选）。
// token 为空按匿名请求（公开仓库站点侧接口）；非空时带令牌走 OpenAPI（私有仓库）。
func fetchReleaseByAPI(endpoints Endpoints, token, channel string) (ReleaseInfo, error) {
	releases, err := fetchReleaseList(endpoints, token)
	if err != nil {
		return ReleaseInfo{}, err
	}
	return parseReleaseAPIResponse(releases, channel)
}

// sdkClient 版本检测用的 SDK 客户端构造（基址与鉴权按 token 有无选择路径）。
// 测试经 Endpoints 把基址指到 httptest 服务。
func sdkClient(base, token string) (*cnb.Client, error) {
	c := cnb.NewClient(&http.Client{Timeout: 15 * time.Second, Transport: acceptJSON{}})
	// 站点侧/镜像基址可能不带尾斜杠，SDK 要求带 —— 统一补齐。
	u, err := url.Parse(strings.TrimRight(base, `/`) + `/`)
	if err != nil {
		return nil, fmt.Errorf(`Releases 基址无效 %q: %w`, base, err)
	}
	c.BaseURL = u
	if strings.TrimSpace(token) != `` {
		c = c.WithAuthToken(token)
	}
	return c, nil
}

// fetchReleaseList 拉取 Releases 接口的原始发布列表（发布详情与发布说明共用同一请求）。
// token 为空时按匿名请求站点侧接口（公开仓库无需认证）；非空时带令牌走 OpenAPI。
func fetchReleaseList(endpoints Endpoints, token string) ([]apiRelease, error) {
	base, repo := endpoints.WebHost, endpoints.RepoSlug
	if strings.TrimSpace(token) != `` {
		base = endpoints.APIHost
	}
	client, err := sdkClient(base, token)
	if err != nil {
		return nil, err
	}
	sdkReleases, _, err := client.Releases.ListReleases(context.Background(), repo,
		&cnb.ListReleasesOptions{Page: 1, PageSize: 100})
	if err != nil {
		return nil, fmt.Errorf(`请求 Releases 接口失败: %w`, err)
	}
	releases := make([]apiRelease, 0, len(sdkReleases))
	for _, r := range sdkReleases {
		item := apiRelease{
			TagName:    r.TagName,
			Body:       r.Body,
			Prerelease: r.Prerelease,
			Draft:      r.Draft,
			CreatedAt:  r.CreatedAt,
			UpdatedAt:  r.UpdatedAt,
		}
		for _, a := range r.Assets {
			item.Assets = append(item.Assets, apiAsset{
				Name:      a.Name,
				UpdatedAt: a.UpdatedAt,
				CreatedAt: a.CreatedAt,
			})
		}
		releases = append(releases, item)
	}
	return releases, nil
}

// sdkAccept SDK 生成代码里写死的媒体类型（cnb.cnb.go 的 mediaType）。
const sdkAccept = `application/vnd.cnb.api+json`

// acceptJSON 把 SDK 写死的 Accept 改写为 application/json（站点侧匿名只认它）；
// 其余请求原样透传（附件下载对 Accept 不敏感）。
type acceptJSON struct{}

func (acceptJSON) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Header.Get(`Accept`) == sdkAccept {
		req.Header.Set(`Accept`, `application/json`)
	}
	return http.DefaultTransport.RoundTrip(req)
}

// decodeReleases 解析 Releases 响应体（供接口拉取与单测共用）
func decodeReleases(body []byte) ([]apiRelease, error) {
	var releases []apiRelease
	if err := json.Unmarshal(body, &releases); err != nil {
		return nil, fmt.Errorf(`解析 Releases 响应失败: %w`, err)
	}
	return releases, nil
}

// parseReleaseAPIResponse 解析 Releases 接口响应，返回该通道的最新版本：
//
//	stable : 按列表顺序（时间倒序）取第一条正式发布
//	dev    : 在全部发布（含预发布）中取版本号最高的一条——不能直接取首条，
//	         维护分支的热修复发布可能晚于开发分支的预发布版本，
//	         而开发通道应始终跟踪版本号最高的构建
func parseReleaseAPIResponse(releases []apiRelease, channel string) (ReleaseInfo, error) {
	if channel == ChannelDev {
		return latestDevRelease(releases)
	}
	for _, release := range releases {
		if release.Draft || release.Prerelease {
			continue
		}
		version := Normalize(release.TagName)
		if version == `` {
			continue
		}
		return ReleaseInfo{Version: version, Body: strings.TrimSpace(release.Body)}, nil
	}
	return ReleaseInfo{}, fmt.Errorf(`暂无正式发布版本`)
}

// latestDevRelease 开发通道：在全部发布（草稿除外）中取版本号最高的一条
func latestDevRelease(releases []apiRelease) (ReleaseInfo, error) {
	best := ReleaseInfo{}
	for _, release := range releases {
		if release.Draft {
			continue
		}
		version := Normalize(release.TagName)
		if version == `` {
			continue
		}
		if best.Version == `` || preferVersion(version, best.Version, true) {
			best = ReleaseInfo{Version: version, Body: strings.TrimSpace(release.Body)}
		}
	}
	if best.Version == `` {
		return ReleaseInfo{}, fmt.Errorf(`暂无发布版本`)
	}
	return best, nil
}
