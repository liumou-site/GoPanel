// store_app_version_cache.go 应用「安装版本」的进程内缓存与全局失效入口。
//
// 安装预览与安装任务会先后解析同一个应用的版本列表，60 秒 TTL 让两次解析
// 共用一次远端请求；失败结果同样缓存，避免镜像仓库不可达时每次安装计划都
// 重试完整超时。
package service

import (
	"fmt"
	"strings"
	"sync"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// storeTagCacheTTL 版本列表进程内缓存时长：安装预览与安装任务两次解析
// 共用一次远端请求（缓存过期后由下次解析重新拉取）
const storeTagCacheTTL = 60 * time.Second

// storeTagCacheEntry 一次 tag 拉取的缓存条目（result 与 err 恰有一个非空：
// 失败结果同样缓存，避免镜像仓库不可达时每次安装计划都重试完整超时）
type storeTagCacheEntry struct {
	result *StoreRepoTagsResult
	err    error
	at     time.Time
}

// storeTagCache 进程内缓存（key = 仓库键 + 应用标识 + 安装类型）
var storeTagCache sync.Map

// storeVersionTagFetcher 平台版本列表取数入口（单测替换为桩，避免请求真实平台）
var storeVersionTagFetcher = storeAppVersionTagsCached

// storeRegistryTagFetcher / storeGitTagFetcher / storeImageTagFetcher
// 三个数据源的取数入口（单测替换为桩）。
var (
	storeRegistryTagFetcher = storeAppRegistryTags
	storeGitTagFetcher      = FetchStoreRepoTags
	storeImageTagFetcher    = storeAppImageTags
)

// storeAppVersionTagsCached 应用版本列表（命中未过期缓存时不请求远端；
// 成功与失败结果共享同一 TTL）
func storeAppVersionTagsCached(app *storedata.App, spec *StoreAppSpec, typ string) (*StoreRepoTagsResult, error) {
	// 缓存键必须用实际取数类型：请求传 binary 但应用只声明 docker 时，取数会
	// 按 docker 走镜像 tag，若键仍写 binary 就会与清理方（同样归一化）错开
	key := storeAppTagCacheKey(app, storeAppVersionType(app, spec, typ))
	if strings.Compare(key, ``) == 0 {
		return nil, fmt.Errorf(`应用记录为空，无法获取平台版本列表`)
	}
	if entry, ok := storeTagCache.Load(key); ok {
		cached, _ := entry.(storeTagCacheEntry)
		if (cached.result != nil || cached.err != nil) && time.Since(cached.at) < storeTagCacheTTL {
			return cached.result, cached.err
		}
	}
	result, err := storeAppVersionTags(app, spec, typ)
	storeTagCache.Store(key, storeTagCacheEntry{result: result, err: err, at: time.Now()})
	return result, err
}

// clearStoreAppTagCache 失效应用的版本列表缓存（更新成功后立即重查目标版本）。
// 与 storeAppVersionTagsCached 用同一套归一化类型，避免清理错键。
func clearStoreAppTagCache(app *storedata.App, typ string) {
	if app == nil {
		return
	}
	spec, _ := ParseStoreApp([]byte(app.Spec))
	if key := storeAppTagCacheKey(app, storeAppVersionType(app, spec, typ)); strings.Compare(key, ``) != 0 {
		storeTagCache.Delete(key)
	}
}

// storeAppTagCacheKey 缓存键：同一应用（仓库键 + 标识 + 安装类型）唯一
// （双类型应用 docker / binary 的版本来源不同，不能共用同一份缓存）
func storeAppTagCacheKey(app *storedata.App, typ string) string {
	if app == nil {
		return ``
	}
	repoKey := strings.TrimSpace(app.RepoKey)
	ident := strings.TrimSpace(app.Ident)
	if strings.Compare(repoKey, ``) == 0 || strings.Compare(ident, ``) == 0 {
		return ``
	}
	return repoKey + `#` + ident + `#` + strings.TrimSpace(typ)
}

// InvalidateVersionTagCache 清空全部版本列表缓存（成功与失败条目一并清除）。
// 镜像站切换后调用：Docker Hub 的 tag 取数按「镜像站优先」编排，旧缓存对应
// 切换前的链路，不清掉会让安装向导在 TTL 内继续展示旧镜像源的取数结果。
func InvalidateVersionTagCache() {
	storeTagCache.Range(func(key, _ any) bool {
		storeTagCache.Delete(key)
		return true
	})
}
