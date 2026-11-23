// store_repo_tags_mirror.go Docker Hub tag 查询的国内网络适配：镜像站优先、直连兜底。
//
// 背景（2026-11-21）：国内网络直连 Docker Hub（registry-1.docker.io 与令牌服务
// auth.docker.io）不可达，标准 v2 取数（store_repo_tags_image.go）直接超时，
// Docker 应用的版本检查因此拿不到 Hub 镜像的 tag 列表。面板已有镜像站配置
// （settings/docker 的镜像站 KV，与面板发起的拉取共用同一份配置），镜像站同时
// 代理 Hub 的 /v2/ 接口——公开镜像匿名可读（docker.1ms.run / docker.1panel.live
// 实测匿名 200 返回 tags/list），tag 查询复用同一份配置即可。
//
// 适配口径（CNB 等国内平台镜像仓库不受影响，始终直连）：
//   - Docker Hub（含 registry-1.docker.io 等别名）：配置了面板镜像站时镜像站
//     优先，失败回落直连（海外部署 / 镜像站临时故障时仍可用），两侧都失败时
//     合并原因，用户可据此判断该去检查镜像站配置；
//   - 未配置镜像站：只有直连一路，行为与从前一致。
package service

import (
	"fmt"
	"strings"

	dockersvc "cnb.cool/liumou178/GoPanel/internal/service/settings/docker"
)

// storeImageV2TagFetcher 标准 v2 接口取数入口（单测替换为桩，避免请求真实镜像仓库）
var storeImageV2TagFetcher = fetchStoreImageV2Tags

// storeImageV2From 指定基址的一次标准 v2 取数（单测替换为桩：镜像站优先 /
// 直连兜底的编排验证不请求真实镜像仓库）
var storeImageV2From = fetchStoreImageV2TagsFrom

// storeImageMirrorHost 面板镜像站读取入口（单测替换为桩，不触碰 KV 配置）。
// 值为归一化后的「主机[:端口]」，与面板拉取共用同一份镜像站配置；未配置时为空串。
var storeImageMirrorHost = func() string { return dockersvc.ImageMirrorGet().Mirror }

// fetchStoreImageV2Tags 标准镜像仓库 v2 接口拉取 tag 列表（候选入口逐个尝试，
// 首个成功即返回）：Docker Hub 配置了面板镜像站时镜像站优先、直连兜底；
// CNB 等国内平台及其它仓库（GHCR 等）镜像站不代理，只有直连一路，报错文案
// 与从前一致。经镜像站取数成功时结果仍按归属仓库（docker.io）标注——镜像站
// 只是传输通道，不改变 tag 的身份。
func fetchStoreImageV2Tags(host, path string) (*StoreRepoTagsResult, error) {
	mirror := storeImageHubMirrorBaseURL(host)
	direct := storeImageV2BaseURL(host)
	var bases []string
	if mirror != `` {
		bases = append(bases, mirror)
	}
	bases = append(bases, direct)
	var reasons []string
	for _, base := range bases {
		result, err := storeImageV2From(base, host, path)
		if err == nil {
			return result, nil
		}
		reasons = append(reasons, err.Error())
	}
	if len(reasons) == 1 {
		return nil, fmt.Errorf(`%s`, reasons[0])
	}
	return nil, fmt.Errorf(`镜像站 %s 与直连 %s 均不可用：%s`, mirror, direct, strings.Join(reasons, `；`))
}

// storeImageHubMirrorBaseURL Docker Hub tag 查询的镜像站基址：面板配置了镜像站
// 且目标是 Docker Hub 时返回 `https://<镜像站主机>`（与拉取侧拼接规则一致，
// 镜像站代理 Hub 的 /v2/ 接口）；CNB 等国内平台及其它仓库直连，返回空串。
func storeImageHubMirrorBaseURL(host string) string {
	if !storeIsDockerHubHost(host) {
		return ``
	}
	mirror := strings.TrimSpace(storeImageMirrorHost())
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
