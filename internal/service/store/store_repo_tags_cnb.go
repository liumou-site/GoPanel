// store_repo_tags_cnb.go CNB 平台的 tag 取数：统一走官方 SDK（go-cnb）。
//
// 两条链路（同一平台、同一数据）：
//
//  1. 站点侧（https://cnb.cool，WebHost）：公开仓库匿名可读，Git tag 列表的
//     默认路径；
//  2. OpenAPI（https://api.cnb.cool，APIHost）：私有仓库或制品库 tag 的唯一
//     路径，需配置访问令牌（GOPANEL_CNB_TOKEN，未配置时回退升级用的
//     GOPANEL_UPGRADE_TOKEN）。
//
// SDK 写死的 Accept（vnd.cnb.api+json）在站点侧匿名不认，由 acceptJSON 统一
// 改写为 application/json；令牌缺失时制品库 tag 直接判定为不可用（不请求）。
package service

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"

	"cnb.cool/cnb/sdk/go-cnb/cnb"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"
)

// CNB 站点基址（与升级检测同一套约定；镜像/私有部署可后续通过配置覆盖）
const (
	storeCNBWebHost = `https://cnb.cool`
	storeCNBAPIHost = `https://api.cnb.cool`
)

// CNB 访问令牌环境变量：store 专用优先，未配置时复用升级检测的令牌
const (
	storeCNBTokenEnv         = `GOPANEL_CNB_TOKEN` // #nosec G101 -- 常量是环境变量名而非令牌值，令牌由 os.Getenv 运行时读取
	storeCNBTokenFallbackEnv = `GOPANEL_UPGRADE_TOKEN`
)

// sdkAccept SDK 生成代码里写死的媒体类型（cnb.cnb.go 的 mediaType）
const sdkAccept = `application/vnd.cnb.api+json`

// storeCNBToken 返回可用的 CNB 访问令牌（未配置时为空串）
func storeCNBToken() string {
	if token := strings.TrimSpace(os.Getenv(storeCNBTokenEnv)); strings.Compare(token, ``) != 0 {
		return token
	}
	return strings.TrimSpace(os.Getenv(storeCNBTokenFallbackEnv))
}

// acceptJSON 把 SDK 写死的 Accept 改写为 application/json（站点侧匿名只认它）；
// 其余请求原样透传。底层经 httpx.Base 走面板「代理地址」设置（每请求动态生效）。
type acceptJSON struct{}

func (acceptJSON) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.Compare(req.Header.Get(`Accept`), sdkAccept) == 0 {
		req.Header.Set(`Accept`, `application/json`)
	}
	return httpx.Base().RoundTrip(req)
}

// storeCNBClient 构造 SDK 客户端：基址必须带尾斜杠，token 非空时携带鉴权头
func storeCNBClient(base, token string) (*cnb.Client, error) {
	c := cnb.NewClient(&http.Client{Timeout: storeTagHTTPTimeout, Transport: acceptJSON{}})
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(base), `/`) + `/`)
	if err != nil {
		return nil, fmt.Errorf(`CNB 基址无效 %q: %w`, base, err)
	}
	c.BaseURL = u
	if strings.Compare(strings.TrimSpace(token), ``) != 0 {
		c = c.WithAuthToken(token)
	}
	return c, nil
}

// fetchStoreCNBGitTags 拉取 CNB 仓库的 Git tag 列表：
// 先匿名走站点侧（公开仓库的常态），失败且配置了令牌时再走 OpenAPI（私有仓库）。
func fetchStoreCNBGitTags(target *storeRepoTarget) ([]StoreRepoTag, error) {
	host := target.Host
	if strings.Compare(host, ``) == 0 {
		host = storeCNBWebHost
	}
	tags, err := storeCNBGitTagsVia(host, target.Slug, ``)
	if err == nil {
		return tags, nil
	}
	if token := storeCNBToken(); strings.Compare(token, ``) != 0 {
		if authed, authedErr := storeCNBGitTagsVia(storeCNBAPIHost, target.Slug, token); authedErr == nil {
			return authed, nil
		}
	}
	return nil, err
}

// storeCNBGitTagsVia 用指定基址与令牌请求一次 Git tag 列表
func storeCNBGitTagsVia(base, slug, token string) ([]StoreRepoTag, error) {
	client, err := storeCNBClient(base, token)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), storeTagHTTPTimeout)
	defer cancel()
	rows, _, err := client.Git.ListTags(ctx, slug, &cnb.ListTagsOptions{Page: 1, PageSize: storeTagLimit})
	if err != nil {
		return nil, err
	}
	tags := make([]StoreRepoTag, 0, len(rows))
	for _, row := range rows {
		if row == nil || strings.Compare(strings.TrimSpace(row.Name), ``) == 0 {
			continue
		}
		tag := StoreRepoTag{Name: row.Name}
		if row.Commit != nil {
			tag.SHA = row.Commit.Sha
			if row.Commit.Commit != nil && row.Commit.Commit.Author != nil {
				tag.Date = row.Commit.Commit.Author.Date
			}
		}
		tags = append(tags, tag)
	}
	return tags, nil
}

// fetchStoreCNBRegistryTags 拉取 CNB 制品库中镜像的 tag 列表（需访问令牌）。
func fetchStoreCNBRegistryTags(pkg storeRegistryPackage) ([]StoreRepoTag, error) {
	token := storeCNBToken()
	if strings.Compare(token, ``) == 0 {
		return nil, fmt.Errorf(`未配置 CNB 访问令牌（%s），无法读取制品库 tag`, storeCNBTokenEnv)
	}
	client, err := storeCNBClient(storeCNBAPIHost, token)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), storeTagHTTPTimeout)
	defer cancel()
	detail, _, err := client.Registries.ListPackageTags(ctx, pkg.Slug, `docker`, pkg.Name,
		&cnb.ListPackageTagsOptions{Page: 1, PageSize: storeTagLimit})
	if err != nil {
		return nil, err
	}
	tags := make([]StoreRepoTag, 0, len(detail.Docker))
	for _, item := range detail.Docker {
		if item == nil || strings.Compare(strings.TrimSpace(item.Name), ``) == 0 {
			continue
		}
		tags = append(tags, StoreRepoTag{Name: item.Name})
	}
	return tags, nil
}
