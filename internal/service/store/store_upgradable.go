// store_upgradable.go 已安装应用的「可升级」判定（二进制口径）。
//
// 本文件的 tag 版本比较只服务二进制应用。Docker 应用按镜像摘要判定更新
// （见 store_docker_update.go / storeUpgradeInfoFor），不再比较 tag 版本。
//
// 判定基准必须是平台实际发布的最新版本，不能只看应用清单写死的 version：
// 上游发版后商店仓库源未必同步，清单 version 常停留在旧值（sshfs-go 发布
// v0.4.1 时清单仍是 0.4.0），只比清单会让升级图标永远不出现。
//
// 取数优先级：
//  1. 历史落库的实际 tag（app.ImageTag）—— 同步已不再写入并会清空，仅兼容旧数据；
//  2. 平台实时最新 tag（storeVersionTagFetcher，60 秒进程缓存，与安装向导同源）
//     —— 覆盖「上游已发版、商店尚未同步」的场景；
//  3. 清单 version —— 前两者都不可用时兜底。
//
// 平台不可读时降级到落库值，不阻断列表；滚动标签版本（dev / latest）没有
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
	TargetTag          string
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
}

// storeUpgradeInfoFor 按部署类型选择更新判定口径：
// Docker 应用只看镜像摘要是否变化，不再比较 tag 版本；二进制应用仍按版本 tag。
// Wait 仅对 Docker 生效：更新预览可等待后台检测，列表必须传 0（只读缓存）。
func (s *StoreService) storeUpgradeInfoFor(p storeUpgradeInfoParams) storeUpgradeInfo {
	typ := ``
	if p.Installed != nil {
		typ = storeInstalledType(p.Installed)
	} else if p.Spec != nil {
		typ = p.Spec.Type
	}
	if typ == StoreTypeDocker {
		status := s.storeDockerAppUpdateStatus(p.App, p.Installed, p.Wait)
		return storeUpgradeInfo{
			Mode:               `image`,
			Upgradable:         status.HasUpdate,
			ImageRef:           status.ImageRef,
			CurrentImageDigest: status.LocalDigest,
			TargetImageDigest:  status.RemoteDigest,
			Warning:            status.Warning,
		}
	}
	tag, upgradable := storeAppUpgradeTarget(p.App, p.Spec, p.CurrentVersion, typ)
	return storeUpgradeInfo{Mode: `tag`, Upgradable: upgradable, TargetTag: tag}
}

// storeAppUpgradeTarget 解析「目标更新版本」与是否可升级。
//
// currentVersion 是判定基准：二进制应用应传入探测到的实际运行版本（应用内自更新后
// 安装记录已过时），探测失败时才回退安装记录版本。typ 为安装类型（双类型应用以
// 安装记录固化的类型决定取数来源）。返回的目标 tag 与更新任务实际使用的版本同源
// （落库 tag → 平台最新 tag），可直接用于预览展示与更新请求。
// 无更新 / 滚动标签（dev / latest，没有「更高版本」概念）时返回空串。
func storeAppUpgradeTarget(app *storedata.App, spec *StoreAppSpec, currentVersion, typ string) (string, bool) {
	currentVersion = strings.TrimSpace(currentVersion)
	if app == nil || !isStoreVersionTag(currentVersion) {
		return ``, false
	}
	// 落库的最新 tag 已经领先当前版本：直接命中，省掉平台请求
	cached := storeCachedLatestVersion(app)
	if StoreVersionNewer(cached, currentVersion) {
		return cached, true
	}
	// 落库值不占优：向平台要最新 tag，覆盖商店未同步的上游新版本
	latest := cached
	if supported, _ := storeAppTagsSupported(app); supported {
		if spec == nil {
			spec, _ = ParseStoreApp([]byte(app.Spec))
		}
		if result, err := storeVersionTagFetcher(app, spec, typ); err == nil && result != nil {
			if tag := firstStoreVersionTagName(result.Tags); tag != `` {
				latest = tag
			}
		}
	}
	if !StoreVersionNewer(latest, currentVersion) {
		return ``, false
	}
	return latest, true
}

// storeCachedLatestVersion 同步落库的最新版本：实际 tag 优先，清单 version 兜底。
// 只认版本形 tag，避免 dev / latest 这类滚动标签参与版本比较。
func storeCachedLatestVersion(app *storedata.App) string {
	if app == nil {
		return ``
	}
	if tag := strings.TrimSpace(app.ImageTag); isStoreVersionTag(tag) {
		return tag
	}
	return strings.TrimSpace(app.Version)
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
