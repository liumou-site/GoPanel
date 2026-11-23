// store_repo_tags_mirror.go Docker Hub tag 查询的国内网络适配：加速站点优先、直连兜底。
//
// 背景（2026-11-21）：国内网络直连 Docker Hub（registry-1.docker.io 与令牌服务
// auth.docker.io）不可达，标准 v2 取数（store_repo_tags_image.go）直接超时，
// Docker 应用的版本检查因此拿不到 Hub 镜像的 tag 列表。面板已有镜像站配置
// （settings/docker 的镜像站 KV，与面板发起的拉取共用同一份配置），镜像站同时
// 代理 Hub 的 /v2/ 接口——公开镜像匿名可读（docker.1ms.run / docker.1panel.live
// 实测匿名 200 返回 tags/list），tag 查询复用同一份配置即可。
//
// 取数入口的编排（2026-11-23 用户拍板）：
//   - 默认（mirror_first）面板加速站点优先、直连兜底：国内网络默认走加速站点，
//     海外部署 / 加速站点临时故障时仍能直连；
//   - 「商店设置 → 优先方式」可改为 direct_first（直连优先、加速站点兜底）或
//     mirror_only（只走加速站点，不浪费直连超时）；
//   - 面板加速未配置镜像站时，默认取加速源列表里首个可用站点作为加速站点
//     （见 storeImageHubMirrorHost），开箱即用、无需先去「镜像加速」页应用；
//   - CNB 等国内平台镜像仓库不受影响，始终直连。
package service

import (
	"fmt"
	"strings"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
	hubsvc "cnb.cool/liumou178/GoPanel/internal/service/docker"
	settingssvc "cnb.cool/liumou178/GoPanel/internal/service/settings"
	dockersvc "cnb.cool/liumou178/GoPanel/internal/service/settings/docker"
)

// storeImageV2TagFetcher 标准 v2 接口取数入口（单测替换为桩，避免请求真实镜像仓库）
var storeImageV2TagFetcher = fetchStoreImageV2Tags

// storeImageV2From 指定基址的一次标准 v2 取数（单测替换为桩：加速站点优先 /
// 直连兜底的编排验证不请求真实镜像仓库）
var storeImageV2From = fetchStoreImageV2TagsFrom

// storeImageMirrorHost 面板镜像站读取入口（单测替换为桩，不触碰 KV 配置）。
// 值为归一化后的「主机[:端口]」，与面板拉取共用同一份镜像站配置；未配置时为空串。
var storeImageMirrorHost = func() string { return dockersvc.ImageMirrorGet().Mirror }

// storeImageAutoMirrorHost 面板加速未配置时的兜底加速站点（单测替换为桩）：
// 加速源 KV 缓存里首个在线、可选、公开的源；只读缓存不请求上游，取不到为空串。
var storeImageAutoMirrorHost = func() string { return hubsvc.AutoMirrorSite() }

// storeHubTagPriority Docker Hub tag 取数的优先方式（商店设置，单测可替换）。
var storeHubTagPriority = func() string {
	cfg := settingssvc.StoreSettingsGet()
	if cfg == nil {
		return settingsdata.DefaultStoreHubTagPriority
	}
	return settingsdata.NormalizeStoreHubTagPriority(cfg.HubTagPriority)
}

// fetchStoreImageV2Tags 标准镜像仓库 v2 接口拉取 tag 列表（按商店设置的优先
// 方式编排候选入口，首个成功即返回）：Docker Hub 默认加速站点优先、直连兜底；
// CNB 等国内平台及其它仓库（GHCR 等）镜像站不代理，只有直连一路，报错文案
// 与从前一致。经加速站点取数成功时结果仍按归属仓库（docker.io）标注——加速
// 站点只是传输通道，不改变 tag 的身份。
func fetchStoreImageV2Tags(host, path string) (*StoreRepoTagsResult, error) {
	direct := storeImageV2BaseURL(host)
	// 非 Hub 仓库：加速站点不为其代理，直连一路
	if !storeIsDockerHubHost(host) {
		return storeImageV2From(direct, host, path)
	}
	mirror := storeImageHubMirrorBaseURL(host)
	switch storeHubTagPriority() {
	case settingsdata.StoreHubTagPriorityDirectFirst:
		// 直连优先、加速站点兜底：海外网络下先走官方，失败再由加速站点救场
		if mirror == `` {
			return storeImageV2From(direct, host, path)
		}
		return storeImageV2TryTwo(host, path, false, mirror, direct)
	case settingsdata.StoreHubTagPriorityMirrorOnly:
		// 只走加速站点：没有可用加速站点时直接报错，避免再等一次直连超时
		if mirror == `` {
			return nil, fmt.Errorf(`Docker Hub tag 取数已设为「仅加速站点」，但未配置镜像站且加速源暂无可选站点，请在「镜像加速」页应用一个加速站点`)
		}
		result, err := storeImageV2From(mirror, host, path)
		if err != nil {
			return nil, fmt.Errorf(`加速站点 %s 不可用（仅加速站点模式）：%w`, mirror, err)
		}
		return result, nil
	default: // StoreHubTagPriorityMirrorFirst
		// 加速站点优先、直连兜底（默认口径）
		if mirror == `` {
			return storeImageV2From(direct, host, path)
		}
		return storeImageV2TryTwo(host, path, true, mirror, direct)
	}
}

// storeImageV2TryTwo 加速站点 + 直连两个候选入口按序尝试（mirrorFirst 决定先
// 试哪个），首个成功即返回；都失败时合并原因并点名两侧入口——用户据此判断
// 该去检查加速站点配置还是本机出网。
func storeImageV2TryTwo(host, path string, mirrorFirst bool, mirror, direct string) (*StoreRepoTagsResult, error) {
	order := []string{direct, mirror}
	if mirrorFirst {
		order = []string{mirror, direct}
	}
	var reasons []string
	for _, base := range order {
		result, err := storeImageV2From(base, host, path)
		if err == nil {
			return result, nil
		}
		reasons = append(reasons, err.Error())
	}
	if mirrorFirst {
		return nil, fmt.Errorf(`加速站点 %s 与直连 %s 均不可用：%s`, mirror, direct, strings.Join(reasons, `；`))
	}
	return nil, fmt.Errorf(`直连 %s 与加速站点 %s 均不可用：%s`, direct, mirror, strings.Join(reasons, `；`))
}

// storeImageHubMirrorBaseURL Docker Hub tag 查询的加速站点基址：面板镜像站已配置
// 时用它，未配置时取加速源列表里首个可用站点（默认即走加速站点）；目标是
// Docker Hub 以外仓库或两边都取不到站点时返回空串（调用方按直连处理）。
func storeImageHubMirrorBaseURL(host string) string {
	if !storeIsDockerHubHost(host) {
		return ``
	}
	// 面板加速配置的站点优先；未配置时才用加速源里的自动站点
	mirror := storeImageMirrorHost()
	if strings.TrimSpace(mirror) == `` {
		mirror = storeImageAutoMirrorHost()
	}
	mirror = strings.TrimSpace(mirror)
	mirror = strings.TrimPrefix(mirror, `https://`)
	mirror = strings.TrimPrefix(mirror, `http://`)
	mirror = strings.TrimSuffix(mirror, `/`)
	if mirror == `` {
		return ``
	}
	return `https://` + mirror
}

// storeIsDockerHubHost 是否 Docker Hub 域名（storeImageRepo 归一出的 host，
// 与镜像拉取侧 isDockerHubHost 同口径：带端口的 docker.io:443 也算 Hub）。
func storeIsDockerHubHost(host string) bool {
	switch storeDockerHubHostname(host) {
	case `docker.io`, `index.docker.io`, `registry-1.docker.io`, `registry.docker.io`:
		return true
	default:
		return false
	}
}

// storeDockerHubHostname 归一化 Hub 域名：小写、去首尾空白与端口。
// 端口只在 Hub 域名上剥离，私有仓库的 host:5000 保持原样。
func storeDockerHubHostname(host string) string {
	value := strings.ToLower(strings.TrimSpace(host))
	if idx := strings.Index(value, `:`); idx >= 0 {
		value = value[:idx]
	}
	return value
}
