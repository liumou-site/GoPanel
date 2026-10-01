// provider_meta_fetch.go 开发通道发布元信息的获取与解析（网络 + 纯函数）。
package upgrade

import (
	"strings"
	"time"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"
	"go.uber.org/zap"
)

// fetchDevReleaseMeta 获取开发通道（dev 标签）的发布元信息。
//
// 优先取本机架构升级包附件的最后上传时间（assetName 命中）；命不中时用
// Release 自身的更新时间兜底；都取不到时间则返回零值 Time（调用方据此提示
// 「无法判断」，不得默认已是最新）。
//
// token 为空走公开接口（匿名）；非空时先试带令牌的 OpenAPI，失败再退回公开接口
// —— 私有仓库只能靠前者，公开仓库两者皆可。
func fetchDevReleaseMeta(endpoints Endpoints, token, assetName string) (ReleaseMeta, error) {
	releases, err := fetchReleaseList(endpoints.publicReleaseAPIURL(), ``)
	if err == nil {
		return parseDevReleaseMeta(releases, assetName), nil
	}
	if strings.TrimSpace(token) == `` {
		return ReleaseMeta{}, err
	}
	logger.UpgradeInfo(`公开 Releases 接口不可用，改用带令牌的 OpenAPI`, zap.Error(err))
	authed, authedErr := fetchReleaseList(endpoints.releaseAPIURL(), token)
	if authedErr != nil {
		return ReleaseMeta{}, authedErr
	}
	return parseDevReleaseMeta(authed, assetName), nil
}

// parseDevReleaseMeta 从发布列表中定位 dev 发布并解析其时间判据（纯函数，便于单测）
func parseDevReleaseMeta(releases []apiRelease, assetName string) ReleaseMeta {
	for _, release := range releases {
		if strings.ToLower(strings.TrimSpace(release.TagName)) != devReleaseTag {
			continue
		}
		meta := ReleaseMeta{Tag: devReleaseTag, Body: strings.TrimSpace(release.Body)}
		if at := assetTime(release, assetName); !at.IsZero() {
			meta.Time = at
			meta.TimeSource = timeSourceAsset
			return meta
		}
		if at := parseReleaseTime(release.UpdatedAt); !at.IsZero() {
			meta.Time = at
			meta.TimeSource = timeSourceRelease
		}
		return meta
	}
	return ReleaseMeta{}
}

// assetTime 取 dev 发布下指定附件（本机架构升级包）的最后上传时间；无此附件返回零值
func assetTime(release apiRelease, assetName string) time.Time {
	for _, asset := range release.Assets {
		if !strings.EqualFold(strings.TrimSpace(asset.Name), assetName) {
			continue
		}
		// 覆盖式上传时 updated_at 是最新一次；老数据缺 updated_at 时退 created_at
		if at := parseReleaseTime(asset.UpdatedAt); !at.IsZero() {
			return at
		}
		return parseReleaseTime(asset.CreatedAt)
	}
	return time.Time{}
}

// parseReleaseTime 解析 Releases 接口的 RFC3339 时间戳（空值/非法返回零值）
func parseReleaseTime(value string) time.Time {
	value = strings.TrimSpace(value)
	if value == `` {
		return time.Time{}
	}
	at, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}
	}
	return at.UTC()
}
