// store_upgradable.go 已安装应用的「可升级」判定。
//
// 二进制应用按版本 tag 判定；Docker 应用以镜像摘要为主，镜像 tag 写死版本时
// 辅以镜像仓库 tag 比较（见 storeUpgradeInfoFor）。tag 版本比较的取数与应用
// 市场同源（本地快照），避免两处判定结果分叉。
//
// 判定基准必须是平台实际发布的最新版本，不能只看应用清单写死的 version：
// 上游发版后商店仓库源未必同步，清单 version 常停留在旧值（sshfs-go 发布
// v0.4.1 时清单仍是 0.4.0），只比清单会让升级图标永远不出现。
//
// 取数优先级（storeUpgradeTargetTags，与应用市场同源）：
//  1. 本地 tag 快照（store_app_tag，每日同步）—— 市场展示的版本就是它；
//  2. 平台实时最新 tag —— 无快照 / 主动检查时取数并更新快照；
//  3. 清单 version —— 平台与快照都不可用时兜底。
//
// 平台不可读时降级到清单版本，不阻断列表；滚动标签版本（dev / latest）没有
// 「更高版本」的概念，一律不提示升级。
package service

import (
	"strings"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// storeUpgradeInfo 一次更新判定结果。
// Mode 区分口径：image（Docker 按镜像摘要）/ tag（二进制按版本 tag）。
type storeUpgradeInfo struct {
	Mode               string
	Upgradable         bool
	TargetTag          string // 可升级时的目标 tag 原文（v 前缀以平台为准）
	LatestVersion      string // 平台最新版本 tag 原文，供「已是最新」标签展示
	IsLatest           bool   // 版本可判定且当前已等于 / 高于平台最新版本
	ImageRef           string
	CurrentImageDigest string
	TargetImageDigest  string
	Warning            string
}

// storeUpgradeInfoParams storeUpgradeInfoFor 的入参。
//
// 规范要求参数结构放 model/store/params.go，但 Spec 的类型 StoreAppSpec 定义在
// service 包（model 不能反向 import service，否则循环依赖），故就地定义在消费方旁。
type storeUpgradeInfoParams struct {
	App            *storedata.App       // 商店应用（清单与落库 tag 来源）
	Spec           *StoreAppSpec        // 应用清单（nil 时按 Installed / App 推导安装类型）
	Installed      *storedata.Installed // 安装记录（nil = 未安装）
	CurrentVersion string               // 判定基准版本（二进制应用传探测到的实际运行版本）
	// Wait 仅 Docker 生效：更新预览可等待后台检测；列表必须传 0（只读缓存）。
	Wait time.Duration
	// Force 主动「检查更新」时为 true：绕开快照时效重新取最新 tag；列表 / 预览为 false。
	Force bool
}

// storeUpgradeInfoFor 按部署类型选择更新判定口径：
// Docker 应用以镜像摘要为主、镜像 tag 版本比较为辅；二进制应用按版本 tag。
// Wait 仅对 Docker 生效：更新预览可等待后台检测，列表必须传 0（只读缓存）。
func (s *StoreService) storeUpgradeInfoFor(p storeUpgradeInfoParams) storeUpgradeInfo {
	typ := storeVersionSourceType(p.App, p.Spec, p.Installed)
	// 与应用市场同源：读本地 tag 快照（过期则实时刷新），不再用另一份 60s 缓存
	tags := s.storeUpgradeTargetTags(p.App, p.Spec, typ, p.Force)
	var allTags []StoreRepoTag
	if tags != nil {
		allTags = tags.Tags
	}
	latest := firstStoreVersionTagName(allTags)
	current := strings.TrimSpace(p.CurrentVersion)
	newer := storeNewerUpgradeTag(tags, current)
	// 只有拿到真实平台数据（Source 非空）才敢说「已是最新」；清单 version 兜底
	// 不代表平台最新版本，不能给「已是最新」标签，否则会误导用户。
	hasPlatformData := tags != nil && strings.Compare(strings.TrimSpace(tags.Source), ``) != 0
	isLatest := hasPlatformData && strings.Compare(latest, ``) != 0 && isStoreVersionTag(current) &&
		!StoreVersionNewer(latest, current) && strings.Compare(newer, ``) == 0

	if strings.Compare(typ, StoreTypeDocker) == 0 {
		status := s.storeDockerAppUpdateStatus(p.App, p.Installed, p.Wait)
		// 摘要变化是 Docker 更新主口径；镜像 tag 写死版本的应用同 tag 远端摘要不变，
		// 只能靠平台新 tag 才能发现新版本 —— 两者任一命中即提示更新。
		if status.HasUpdate {
			return storeUpgradeInfo{Mode: `image`, Upgradable: true, ImageRef: status.ImageRef,
				CurrentImageDigest: status.LocalDigest, TargetImageDigest: status.RemoteDigest,
				Warning: status.Warning, LatestVersion: latest}
		}
		// 只认镜像仓库实际 tag：源码 Git tag（Source=git）绝不参与 Docker 版本判定，
		// 否则「镜像没更新但源码发了新版」会误报。
		if strings.Compare(newer, ``) != 0 && tags != nil && strings.Compare(tags.Source, storeTagSourceRegistry) == 0 {
			return storeUpgradeInfo{Mode: `tag`, Upgradable: true, TargetTag: newer, LatestVersion: latest}
		}
		return storeUpgradeInfo{Mode: `image`, Warning: status.Warning, LatestVersion: latest, IsLatest: isLatest}
	}

	if strings.Compare(newer, ``) != 0 {
		return storeUpgradeInfo{Mode: `tag`, Upgradable: true, TargetTag: newer, LatestVersion: latest}
	}
	return storeUpgradeInfo{Mode: `tag`, LatestVersion: latest, IsLatest: isLatest}
}

// firstStoreVersionTagName 取列表中第一个版本形 tag（sortStoreTags 保证版本形
// 排在最前，此处仍按匹配扫描，防御未排序输入）；没有版本形 tag 返回空串。
func firstStoreVersionTagName(tags []StoreRepoTag) string {
	for _, tag := range tags {
		if isStoreVersionTag(tag.Name) {
			return tag.Name
		}
	}
	return ``
}
