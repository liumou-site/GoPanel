// store_upgradable.go 已安装应用的「可升级」判定。
//
// 判定基准必须是平台实际发布的最新版本，不能只看应用清单写死的 version：
// 上游发版后商店仓库源未必同步，清单 version 常停留在旧值（sshfs-go 发布
// v0.4.1 时清单仍是 0.4.0），只比清单会让升级图标永远不出现。
//
// 取数优先级：
//  1. 同步落库的实际 tag（app.ImageTag）—— 已新于安装版本时直接判定，零网络开销；
//  2. 平台实时最新 tag（storeVersionTagFetcher，60 秒进程缓存，与安装向导同源）
//     —— 覆盖「上游已发版、商店尚未同步」的场景；
//  3. 清单 version —— 前两者都不可用时兜底。
//
// 平台不可读时降级到落库值，不阻断列表；滚动标签版本（dev / latest）没有
// 「更高版本」的概念，一律不提示升级。
package service

import (
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// storeAppUpgradable 判断已安装应用是否有新版本可升级。
func storeAppUpgradable(app *storedata.App, spec *StoreAppSpec, installedVersion string) bool {
	if app == nil || !isStoreVersionTag(installedVersion) {
		return false
	}
	// 落库的最新 tag 已经领先安装版本：直接命中，省掉平台请求
	cached := storeCachedLatestVersion(app)
	if StoreVersionNewer(cached, installedVersion) {
		return true
	}
	// 落库值不占优：向平台要最新 tag，覆盖商店未同步的上游新版本
	latest := cached
	if supported, _ := storeAppTagsSupported(app); supported {
		if spec == nil {
			spec, _ = ParseStoreApp([]byte(app.Spec))
		}
		if result, err := storeVersionTagFetcher(app, spec); err == nil && result != nil {
			if tag := firstStoreVersionTagName(result.Tags); tag != `` {
				latest = tag
			}
		}
	}
	return StoreVersionNewer(latest, installedVersion)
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
