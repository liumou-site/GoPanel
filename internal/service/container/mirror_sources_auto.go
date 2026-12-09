// mirror_sources_auto.go 加速源自动站点：给「Docker Hub tag 查询」提供开箱即用的
// 加速站点，不依赖用户先打开「镜像加速」页。
//
// 背景（2026-11-24 用户实测）：原来的兜底只读 KV 缓存 system.docker_mirror_sources，
// 而这份缓存只有用户打开过「镜像加速」页（或应用过加速源）才写入——新装面板从未
// 访问过该页时兜底站点为空，tag 查询仍然直连 registry-1.docker.io 超时，表现为
// 「面板加速没生效」。
//
// 现在的口径：缓存未命中时**主动拉取一次**加速源列表并落缓存（带进程内冷却，
// 失败后 5 分钟内不重复尝试，避免每次 tag 查询都白等一次上游超时），再从中挑
// 「在线 + 可选 + 公开」的站点，按需要返回前 N 个做候选。
package container

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"

	"go.uber.org/zap"
)

// mirrorSourcesRefreshCooldown 缓存缺失时主动拉取的最小间隔：失败后不反复
// 为每次 tag 查询再等一轮上游超时。
const mirrorSourcesRefreshCooldown = 5 * time.Minute

var (
	mirrorSourcesRefreshMu   sync.Mutex
	mirrorSourcesLastAttempt time.Time
)

// AutoMirrorSite 面板加速未配置镜像站时的兜底加速站点（列表首个）：加速源里
// 「在线 + 可选 + 公开」的源，返回主机[:端口]（协议与路径已去掉，可直接拼镜像
// 引用或加 https:// 当接口基址）。缓存缺失时会主动拉取一次（见 AutoMirrorSites）。
//
// 用途：应用商店的 Docker Hub tag 查询默认走加速站点（国内直连 registry-1
// .docker.io 超时），用户没在「镜像加速」页应用过面板加速时也能开箱取到 tag。
func AutoMirrorSite() string {
	if sites := AutoMirrorSites(1); len(sites) > 0 {
		return sites[0]
	}
	return ``
}

// AutoMirrorSites 面板加速未配置镜像站时的兜底加速站点列表（主机[:端口]）：
// 取加速源里「在线 + 可选 + 公开 + 非官方」的源，按列表顺序最多返回 max 个。
// 缓存缺失时主动拉取一次（成功后落缓存）；仍取不到时返回空切片，调用方按直连处理。
func AutoMirrorSites(max int) []string {
	if max <= 0 {
		return nil
	}
	items, ok := loadMirrorSourcesCacheItems()
	if !ok {
		items, ok = refreshMirrorSourcesCache()
	}
	if !ok {
		return nil
	}
	return autoMirrorSitesFrom(items, max)
}

// autoMirrorSitesFrom 从加速源列表挑可匿名查询的站点（纯函数，便于单测）：
// 官方源（Selectable=false）与需登录的源（access!=public）跳过，返回主机[:端口]。
func autoMirrorSitesFrom(items []MirrorSource, max int) []string {
	if max <= 0 {
		return nil
	}
	out := make([]string, 0, max)
	for _, it := range onlineMirrorSources(items) {
		if !it.Selectable || it.Official {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(it.Access), `public`) {
			continue
		}
		host := mirrorRefHost(it.URL)
		if strings.Compare(host, ``) == 0 {
			continue
		}
		out = append(out, host)
		if len(out) >= max {
			break
		}
	}
	return out
}

// refreshMirrorSourcesCache 主动拉取一次加速源并落缓存（受冷却限制）。
func refreshMirrorSourcesCache() ([]MirrorSource, bool) {
	mirrorSourcesRefreshMu.Lock()
	if !mirrorSourcesLastAttempt.IsZero() && time.Since(mirrorSourcesLastAttempt) < mirrorSourcesRefreshCooldown {
		mirrorSourcesRefreshMu.Unlock()
		return nil, false
	}
	mirrorSourcesLastAttempt = time.Now()
	mirrorSourcesRefreshMu.Unlock()

	fetch := fetchMirrorSourcesRemote()
	if fetch.Err != nil || len(fetch.Items) == 0 {
		logger.Warn(`加速源自动获取失败（Docker Hub tag 查询回落直连）`, zap.Error(fetch.Err))
		return nil, false
	}
	if err := storeMirrorSourcesCache(fetch.Items); err != nil {
		// 缓存写失败不阻断本次使用：本次数据仍然可用
		logger.Warn(`加速源缓存写失败`, zap.Error(err))
	}
	return fetch.Items, true
}

// loadMirrorSourcesCacheEntry 读加速源 KV 缓存条目（包级入口：自动站点与本包
// Service 共用同一份读取口径；带 FetchedAt，供页面侧判断缓存是否过期）。
func loadMirrorSourcesCacheEntry() (*mirrorSourcesCache, bool) {
	raw, ok, err := kvrepo.New().GetValue(`system`, mirrorSourcesKVKey)
	if err != nil || !ok || strings.Compare(strings.TrimSpace(raw), ``) == 0 {
		return nil, false
	}
	cached := &mirrorSourcesCache{}
	if jerr := json.Unmarshal([]byte(raw), cached); jerr != nil || len(cached.Items) == 0 {
		return nil, false
	}
	return cached, true
}

// loadMirrorSourcesCacheItems 只取缓存里的加速源列表（自动站点用）。
func loadMirrorSourcesCacheItems() ([]MirrorSource, bool) {
	cached, ok := loadMirrorSourcesCacheEntry()
	if !ok {
		return nil, false
	}
	return cached.Items, true
}

// storeMirrorSourcesCache 写加速源 KV 缓存（包级入口，与 Service 共用同一份结构）。
func storeMirrorSourcesCache(items []MirrorSource) error {
	data, err := json.Marshal(&mirrorSourcesCache{FetchedAt: time.Now().Unix(), Items: items})
	if err != nil {
		return err
	}
	return kvrepo.New().SetValue(`system`, mirrorSourcesKVKey, string(data), `json`)
}
