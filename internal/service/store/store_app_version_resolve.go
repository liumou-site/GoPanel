// store_app_version_resolve.go 应用「安装版本」的最终选择与告警。
//
// 请求显式携带 version 时仍要求命中平台列表：Docker 应用的版本会被写进镜像地址，
// 不能由任意字符串注入。未携带 version 时取平台最新 tag——版本即镜像 tag 是唯一
// 口径，应用描述必须自己引用 `${STORE_IMAGE_TAG}` / `${STORE_APP_VERSION}`。
package service

import (
	"fmt"
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// resolveStoreAppVersion 解析本次安装版本，返回选定的 tag 与需要提示的告警。
//   - 渠道声明滚动标签（开发版）：镜像 tag 固定跟随该标签，安装版本不参与渲染；
//   - 请求带 version：必须命中平台 tag 列表（校验失败报错，避免任意字符串注入镜像）；
//   - 请求不带 version：取平台最新 tag（列表首位）；
//   - 平台不可用 / 列表为空：返回空串，由调用方沿用应用注册版本（只告警不阻断）。
//
// 这里不再判断「应用镜像是否真的引用版本」——版本即镜像 tag 是唯一口径，
// 应用描述必须自己引用 `${STORE_IMAGE_TAG}` / `${STORE_APP_VERSION}`；
// 描述把 tag 写死的历史应用由 store_channel_image_tag.go 在渲染后兜底改写。
func resolveStoreAppVersion(app *storedata.App, spec *StoreAppSpec, req *StoreApplyRequest) (string, []string, error) {
	if storeChannelHasRollingTag(spec, req.Channel) {
		return ``, nil, nil
	}
	result, err := storeVersionTagFetcher(app, spec, req.Type)
	if tag := strings.TrimSpace(req.Version); strings.Compare(tag, ``) != 0 {
		return resolveExplicitStoreVersion(tag, result, err)
	}
	if err != nil || result == nil || len(result.Tags) == 0 {
		return ``, storeVersionFallbackWarnings(app, spec, err), nil
	}
	return result.Tags[0].Name, nil, nil
}

// resolveExplicitStoreVersion 校验用户选定 / 手填的 tag：
//   - 先按 Docker tag 规则做格式校验，杜绝空串与非法字符进入镜像地址；
//   - 平台列表可用时优先命中列表，未命中仍允许按自定义 tag 尝试安装；
//   - 平台列表不可用（网络 / 令牌）时不阻断，直接采用自定义 tag并返回告警。
func resolveExplicitStoreVersion(tag string, result *StoreRepoTagsResult, fetchErr error) (string, []string, error) {
	tag = strings.TrimSpace(tag)
	if err := validateStoreImageTag(tag); err != nil {
		return ``, nil, fmt.Errorf(`版本 tag %q 不合法: %w`, tag, err)
	}
	if fetchErr != nil || result == nil || len(result.Tags) == 0 {
		reason := `平台版本列表不可用`
		if fetchErr != nil {
			reason = fetchErr.Error()
		}
		return tag, []string{fmt.Sprintf(`获取平台版本列表失败（%s），本次按自定义 tag %s 尝试安装`, reason, tag)}, nil
	}
	for _, item := range result.Tags {
		if strings.Compare(item.Name, tag) == 0 {
			return tag, nil, nil
		}
	}
	return tag, []string{fmt.Sprintf(`自定义 tag %s 不在平台当前版本列表中，将按该 tag 尝试安装`, tag)}, nil
}

// storeVersionFallbackWarnings 平台不可用时给出「按注册版本安装」的提示
func storeVersionFallbackWarnings(app *storedata.App, spec *StoreAppSpec, err error) []string {
	if spec == nil || strings.Compare(storeAppRepoURL(app), ``) == 0 {
		return nil // 应用本身没有项目地址：按注册版本安装是常态，不打扰用户
	}
	version := strings.TrimSpace(spec.Version)
	if strings.Compare(version, ``) == 0 {
		version = `商店未声明版本`
	}
	reason := `平台暂无可用的版本 tag`
	if err != nil {
		reason = err.Error()
	}
	return []string{fmt.Sprintf(`获取平台版本列表失败（%s），本次按应用注册版本 %s 安装`, reason, version)}
}

// storeInstallVersion 安装记录版本：选定 tag 优先，否则应用描述版本
func storeInstallVersion(appVersion, tagVersion string) string {
	if strings.Compare(tagVersion, ``) != 0 {
		return tagVersion
	}
	return appVersion
}
