// store_repo_tags_mirror.go Docker Hub tag 查询的国内网络适配：加速站点优先、直连兜底。
//
// 背景（2026-11-21）：国内网络直连 Docker Hub（registry-1.docker.io 与令牌服务
// auth.docker.io）不可达，标准 v2 取数（store_repo_tags_image.go）直接超时，
// Docker 应用的版本检查因此拿不到 Hub 镜像的 tag 列表。面板已有镜像站配置
// （settings/docker 的镜像站 KV，与面板发起的拉取共用同一份配置），镜像站同时
// 代理 Hub 的 /v2/ 接口——公开镜像匿名可读（docker.1ms.run / docker.1panel.live
// 实测匿名 200 返回 tags/list），tag 查询复用同一份配置即可。
//
// 取数入口的编排（2026-11-23 / 11-24 用户拍板）：
//   - 默认（mirror_first）面板加速站点优先、直连兜底：国内网络默认走加速站点，
//     海外部署 / 加速站点临时故障时仍能直连；
//   - 「商店设置 → 优先方式」可改为 direct_first（直连优先、加速站点兜底）或
//     mirror_only（只走加速站点，不浪费直连超时）；
//   - 面板加速未配置镜像站时，自动取加速源列表里前几个可用站点作为候选
//     （见 storeImageAutoMirrorHosts），开箱即用、无需先去「镜像加速」页应用；
//   - 面板镜像站与自动站点都作为候选依次尝试：单个站点抽风不会直接回落直连，
//     全部加速站点失败后直连兜底（取数失败的常见原因是站点自身限流）；
//   - CNB 等国内平台镜像仓库不受影响，始终直连。
package service

import (
	"fmt"
	"strings"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
	hubsvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	settingssvc "cnb.cool/liumou178/GoPanel/internal/service/settings"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
)

// autoMirrorHostCandidates 未配置面板镜像站时，自动站点最多取几个做候选：
// 加速源列表是按社区检测结果排的，前几个一般足够，多了只会拖长失败链路。
const autoMirrorHostCandidates = 3

// storeImageV2TagFetcher 标准 v2 接口取数入口（单测替换为桩，避免请求真实镜像仓库）
var storeImageV2TagFetcher = fetchStoreImageV2Tags

// storeImageV2From 指定基址的一次标准 v2 取数（单测替换为桩：加速站点优先 /
// 直连兜底的编排验证不请求真实镜像仓库）
var storeImageV2From = fetchStoreImageV2TagsFrom

// storeImageAutoMirrorHosts 面板加速未手动配置时的兜底加速站点（单测替换为桩）：
// 加速源里前几个「在线、可选、公开」的源；缓存缺失时会主动拉取一次。
var storeImageAutoMirrorHosts = func() []string { return hubsvc.AutoMirrorSites(autoMirrorHostCandidates) }

// storeImagePanelPool 面板加速镜像池读取入口（单测可替换）：
// custom=true 时严格按 Mirrors 取数，custom=false 时使用自动站点。
var storeImagePanelPool = func() ([]string, bool) {
	cfg := containersvc.ImageMirrorGet()
	return cfg.Mirrors, cfg.Custom
}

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
	mirrors := storeImageHubMirrorBases(host)
	switch storeHubTagPriority() {
	case settingsdata.StoreHubTagPriorityDirectFirst:
		// 直连优先、加速站点兜底：海外网络下先走官方，失败再由加速站点救场
		bases := append([]string{direct}, mirrors...)
		return storeImageV2TryBases(host, path, bases, fmt.Sprintf(`直连 %s 与加速站点 %s`, direct, strings.Join(mirrors, `、`)))
	case settingsdata.StoreHubTagPriorityMirrorOnly:
		// 只走加速站点：没有可用加速站点时直接报错，避免再等一次直连超时
		if len(mirrors) == 0 {
			return nil, fmt.Errorf(`docker hub tag 取数已设为「仅加速站点」，但未配置镜像站且加速源暂无可选站点，请在「镜像加速」页应用一个加速站点`)
		}
		result, err := storeImageV2TryBases(host, path, mirrors, fmt.Sprintf(`加速站点 %s`, strings.Join(mirrors, `、`)))
		if err != nil {
			return nil, fmt.Errorf(`%s 不可用（仅加速站点模式）：%w`, strings.Join(mirrors, `、`), err)
		}
		return result, nil
	default: // StoreHubTagPriorityMirrorFirst
		// 加速站点优先、直连兜底（默认口径）
		if len(mirrors) == 0 {
			return storeImageV2From(direct, host, path)
		}
		bases := append(append([]string{}, mirrors...), direct)
		return storeImageV2TryBases(host, path, bases, fmt.Sprintf(`加速站点 %s 与直连 %s`, strings.Join(mirrors, `、`), direct))
	}
}

// storeImageV2TryBases 依次尝试候选入口（首个成功即返回）；全部失败时返回合并
// 了各侧原因的 error，label 说明这次失败的是哪几类入口——用户据此判断该去检查
// 加速站点配置还是本机出网。
func storeImageV2TryBases(host, path string, bases []string, label string) (*StoreRepoTagsResult, error) {
	reasons := make([]string, 0, len(bases))
	for _, base := range bases {
		result, err := storeImageV2From(base, host, path)
		if err == nil {
			return result, nil
		}
		reasons = append(reasons, err.Error())
	}
	return nil, fmt.Errorf(`%s 均不可用：%s`, label, strings.Join(reasons, `；`))
}

// storeImageHubMirrorBases Docker Hub tag 查询的加速站点候选基址（按优先级）：
// 面板镜像站优先，未配置时取加速源里的自动站点（前几个）；目标是 Docker Hub
// 以外仓库或都取不到站点时返回空切片（调用方按直连处理）。
func storeImageHubMirrorBases(host string) []string {
	if !storeIsDockerHubHost(host) {
		return nil
	}
	// 用户手动维护过镜像池：严格按池内站点取数（池为空即直连）。
	if pool, custom := storeImagePanelPool(); custom {
		return storeImageMirrorBasesFrom(pool)
	}
	// 未手动配置：使用加速源里的自动站点
	mirrors := make([]string, 0, autoMirrorHostCandidates)
	for _, auto := range storeImageAutoMirrorHosts() {
		if base := storeImageMirrorBaseURL(auto); strings.Compare(base, ``) != 0 && !containsString(mirrors, base) {
			mirrors = append(mirrors, base)
		}
	}
	return mirrors
}

// storeImageMirrorBasesFrom 把镜像池转成去重的接口基址列表（空池返回空）。
func storeImageMirrorBasesFrom(pool []string) []string {
	bases := make([]string, 0, len(pool))
	for _, mirror := range pool {
		if base := storeImageMirrorBaseURL(mirror); strings.Compare(base, ``) != 0 && !containsString(bases, base) {
			bases = append(bases, base)
		}
	}
	return bases
}

// storeImageMirrorBaseURL 把「主机[:端口]」整形为接口基址：裁剪空白、去协议与
// 结尾斜杠；空值返回空串。
func storeImageMirrorBaseURL(mirror string) string {
	mirror = strings.TrimSpace(mirror)
	mirror = strings.TrimPrefix(mirror, `https://`)
	mirror = strings.TrimPrefix(mirror, `http://`)
	mirror = strings.TrimSuffix(mirror, `/`)
	if strings.Compare(mirror, ``) == 0 {
		return ``
	}
	return `https://` + mirror
}

// containsString 判断切片里是否已有该值（候选站点去重）。
func containsString(list []string, value string) bool {
	for _, item := range list {
		if strings.Compare(item, value) == 0 {
			return true
		}
	}
	return false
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
