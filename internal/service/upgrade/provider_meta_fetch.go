// provider_meta_fetch.go 开发通道发布元信息的获取与解析（网络 + 纯函数）。
package upgrade

import (
	"io"
	"net/http"
	"strings"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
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
	releases, err := fetchReleaseList(endpoints, ``)
	if err == nil {
		return parseDevReleaseMeta(releases, assetName), nil
	}
	if strings.Compare(strings.TrimSpace(token), ``) == 0 {
		return ReleaseMeta{}, err
	}
	logger.UpgradeInfo(`公开 Releases 接口不可用，改用带令牌的 OpenAPI`, zap.Error(err))
	authed, authedErr := fetchReleaseList(endpoints, token)
	if authedErr != nil {
		return ReleaseMeta{}, authedErr
	}
	return parseDevReleaseMeta(authed, assetName), nil
}

// parseDevReleaseMeta 从发布列表中定位 dev 发布并解析其时间判据（纯函数，便于单测）
func parseDevReleaseMeta(releases []apiRelease, assetName string) ReleaseMeta {
	for _, release := range releases {
		if strings.Compare(strings.ToLower(strings.TrimSpace(release.TagName)), devReleaseTag) != 0 {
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

// assetTime 取 dev 发布这一批构建产物的上传时间判据。
//
// 返回**全部架构升级包（GoPanel-linux-*.tar.gz）里最早的上传完成时刻**：
// 上传顺序不定且单附件可能停滞（实测 amd64 曾比 arm 晚约 38 分钟完成），
// 最早完成的那一个最接近构建完成时刻（实测比 BUILD_DATE 晚约 3 分钟）；
// 用本机架构附件的时间会放大偏差（它可能是最后上传的）。
// 无任何架构附件时退回指定附件（本机架构）的 created_at 兜底。
func assetTime(release apiRelease, assetName string) time.Time {
	var earliest time.Time
	for _, asset := range release.Assets {
		name := strings.TrimSpace(asset.Name)
		if !strings.HasPrefix(name, `GoPanel-linux-`) || !strings.HasSuffix(name, `.tar.gz`) {
			continue
		}
		// 覆盖式上传时 updated_at 是最新一次；老数据缺 updated_at 时退 created_at
		at := parseReleaseTime(asset.UpdatedAt)
		if at.IsZero() {
			at = parseReleaseTime(asset.CreatedAt)
		}
		if at.IsZero() {
			continue
		}
		if earliest.IsZero() || at.Before(earliest) {
			earliest = at
		}
	}
	if !earliest.IsZero() {
		return earliest
	}
	// 没有任何架构附件（异常发布形态）：按原口径取本机架构附件
	for _, asset := range release.Assets {
		if !strings.EqualFold(strings.TrimSpace(asset.Name), assetName) {
			continue
		}
		return parseReleaseTime(asset.CreatedAt)
	}
	return time.Time{}
}

// parseReleaseTime 解析 Releases 接口的 RFC3339 时间戳（空值/非法返回零值）
func parseReleaseTime(value string) time.Time {
	value = strings.TrimSpace(value)
	if strings.Compare(value, ``) == 0 {
		return time.Time{}
	}
	at, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}
	}
	return at.UTC()
}

// buildDateAssetName 构建链路随附件发布的构建时间文件名
// （build-binaries.sh 把 BUILD_DATE 写进 dist/，上传脚本原样上传为 Release 附件）
const buildDateAssetName = `BUILD_DATE`

// maxBuildDateBytes 构建时间文件读取上限（单行 RFC3339，远用不到这么大）
const maxBuildDateBytes = 512

// fetchDevBuildDate 下载发布方随附件发布的 BUILD_DATE（内容为一行 RFC3339 UTC），
// 返回发布方的**真实构建时间**。取不到（未随发布上传 / 请求失败 / 内容非法）
// 返回 false，调用方退回附件上传时间比较。
func fetchDevBuildDate(assetURL string) (time.Time, bool) {
	resp, err := httpClient.Get(assetURL)
	if err != nil || resp == nil {
		return time.Time{}, false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return time.Time{}, false
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBuildDateBytes))
	if err != nil {
		return time.Time{}, false
	}
	value := strings.TrimSpace(string(raw))
	// 防发布页 / 网关把 HTML 错误页当作内容返回：合法构建时间不会这么长
	if len(value) > 64 || strings.ContainsAny(value, "<>{}") {
		return time.Time{}, false
	}
	at, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, false
	}
	return at.UTC(), true
}

// buildBaseVersionAssetName 构建链路随附件发布的实际版本号文件名。
// 开发通道的发布标签恒为 dev，升级预览的「版本」一栏改用该文件展示真实版本
// （build-binaries.sh 从 gvt 版本锚点 internal/bootstrap/bootstrap.go 读取并写入 dist/）。
const buildBaseVersionAssetName = `BUILD_BASE_VERSION`

// maxBuildBaseVersionBytes 版本号文件读取上限（单行版本号，远用不到这么大）
const maxBuildBaseVersionBytes = 128

// fetchDevBuildBaseVersion 下载发布方随附件发布的 BUILD_BASE_VERSION，
// 返回归一化后的实际版本号（去掉可选的 v 前缀）。取不到（未随发布上传 /
// 请求失败 / 内容非法）返回 false，调用方保留 dev 兜底，不影响更新判断。
func fetchDevBuildBaseVersion(assetURL string) (string, bool) {
	resp, err := httpClient.Get(assetURL)
	if err != nil || resp == nil {
		return ``, false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return ``, false
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBuildBaseVersionBytes))
	if err != nil {
		return ``, false
	}
	value := strings.TrimSpace(string(raw))
	return normalizeBuildBaseVersion(value)
}

// normalizeBuildBaseVersion 校验并归一化实际版本号：只接受数字开头的版本串
// （允许 . - + 与字母后缀，如 0.11.31 / 0.11.31-beta），拒绝 dev、HTML 错误页等。
func normalizeBuildBaseVersion(value string) (string, bool) {
	value = strings.TrimPrefix(strings.TrimSpace(value), `v`)
	if strings.Compare(value, ``) == 0 || len(value) > 64 {
		return ``, false
	}
	if value[0] < '0' || value[0] > '9' {
		return ``, false
	}
	for _, r := range value {
		switch {
		case r >= '0' && r <= '9':
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r == '.' || r == '-' || r == '+':
		default:
			return ``, false
		}
	}
	return value, true
}
