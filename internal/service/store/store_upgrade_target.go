// store_upgrade_target.go 已安装应用的版本目标解析（与应用市场同源）。
//
// 版本列表统一读本地快照（store_app_tag，每日同步）：应用市场能看到的最新 tag，
// 已安装列表也用同一口径，避免「市场有新版本、卡片却说已是最新」的分叉。
// 主动「检查更新」会强制刷新快照后再判定。
//
// tag 是平台发布版本号原文：v 前缀取决于平台实际发版格式，这里不增删；
// 仅比较高低时由 StoreVersionNewer 剥离前缀按数字段比。
package service

import (
	"strings"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// storeUpgradeTargetTags 取最新版本列表（本地快照优先）。
// force=true（主动检查更新）绕开进程缓存，实时取数并更新快照；
// force=false（列表 / 预览）只读快照：缺快照时立即返回清单版本兜底并触发
// 后台刷新，绝不在列表请求里同步等待平台（单次 tag 拉取超时 20 秒）。
func (s *StoreService) storeUpgradeTargetTags(app *storedata.App, spec *StoreAppSpec, typ string, force bool) *StoreRepoTagsResult {
	return s.storeUpgradeTargetTagsEx(app, spec, upgradeTagOptions{typ: typ, force: force, syncIfMissing: force})
}

// storeUpgradeTargetTagsEx 是 storeUpgradeTargetTags 的实现：
// syncIfMissing=false 时冷缓存只返回清单兜底并异步刷新（列表/预览）；
// syncIfMissing=true 时同步取一次（版本校验这类用户明确动作）。
// upgradeTagOptions 版本 tag 解析的部署类型与取数策略。
type upgradeTagOptions struct {
	typ           string
	force         bool
	syncIfMissing bool
}

func (s *StoreService) storeUpgradeTargetTagsEx(app *storedata.App, spec *StoreAppSpec, opts upgradeTagOptions) *StoreRepoTagsResult {
	typ, force, syncIfMissing := opts.typ, opts.force, opts.syncIfMissing
	if app == nil {
		return nil
	}
	if spec == nil {
		var err error
		spec, err = ParseStoreApp([]byte(app.Spec))
		if err != nil {
			spec = nil
		}
	}
	installType := storeAppVersionType(app, spec, typ)
	if !force {
		snapshot := storeAppTagSnapshotGet(app, installType)
		if result := storeAppTagResultFromSnapshot(snapshot); result != nil && len(result.Tags) > 0 {
			// 过期则与市场一致：先给旧列表、后台静默刷新，不阻塞请求
			if !storeAppTagSnapshotFresh(snapshot, app, time.Now()) {
				s.refreshAppTagAsync(app, installType)
			}
			return result
		}
		if !syncIfMissing {
			// 冷缓存：列表/预览不能等远端（20 秒超时会把首屏拖死）。先返回
			// 清单版本兜底，同时触发后台刷新；主动「检查更新」才同步取数。
			s.refreshAppTagAsync(app, installType)
			if isStoreVersionTag(app.Version) {
				return &StoreRepoTagsResult{Tags: []StoreRepoTag{{Name: app.Version}}}
			}
			return nil
		}
	}
	clearStoreAppTagCache(app, installType)
	if result, err := storeVersionTagFetcher(app, spec, installType); err == nil && result != nil && len(result.Tags) > 0 {
		storeAppTagSnapshotSave(app, installType, result, nil)
		return result
	}
	// 平台暂不可读：沿用旧快照（含过期数据），实在没有再用清单 version 兜底
	if result := storeAppTagResultFromSnapshot(storeAppTagSnapshotGet(app, installType)); result != nil && len(result.Tags) > 0 {
		return result
	}
	if isStoreVersionTag(app.Version) {
		return &StoreRepoTagsResult{Tags: []StoreRepoTag{{Name: app.Version}}}
	}
	return nil
}

// storeNewerUpgradeTag 返回严格新于 current 的平台 tag 原文（含/不含 v 以平台为准）。
// current 必须是版本形值，滚动标签（dev / latest）没有「更高」概念，不参与判定。
func storeNewerUpgradeTag(result *StoreRepoTagsResult, current string) string {
	if result == nil || !isStoreVersionTag(current) {
		return ``
	}
	for _, tag := range result.Tags {
		name := tag.Name
		if isStoreVersionTag(name) && StoreVersionNewer(name, current) {
			return name
		}
	}
	return ``
}

// storeVersionInPlatformTags 校验版本 tag 是否在当前平台版本中。
// 用于一键更新接收前端 target_tag 时防注入：只接受平台真实存在的 tag。
// 平台暂不可读（无 tag）时返回 false，调用方回退安装记录版本。
func (s *StoreService) storeVersionInPlatformTags(app *storedata.App, spec *StoreAppSpec, typ, version string) bool {
	version = strings.TrimSpace(version)
	if strings.Compare(version, ``) == 0 || validateStoreImageTag(version) != nil {
		return false
	}
	// 校验用户提交的版本 tag 属于用户明确动作：允许冷缓存同步取一次。
	tags := s.storeUpgradeTargetTagsEx(app, spec, upgradeTagOptions{typ: typ, syncIfMissing: true})
	if tags == nil {
		return false
	}
	for _, tag := range tags.Tags {
		if strings.Compare(tag.Name, version) == 0 {
			return true
		}
	}
	return false
}
