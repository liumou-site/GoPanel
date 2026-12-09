// store.go 商店设置：配置持久化（KV system.store_settings）+ 进程内缓存。
//
// 与 login_bg 同一套模式：首次读取从 KV 载入，保存后立刻刷新缓存，安装向导
// 与版本列表无需重启即可拿到新默认值。KV 不可用时保留内存值并回吐错误。
package settings

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"

	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

const (
	storeSettingsKVKey  = `system.store_settings`
	storeSettingsKVType = `system`
)

var (
	storeSettingsMu     sync.RWMutex
	storeSettingsCache  *settingsdata.StoreSettings
	storeSettingsLoaded bool
)

// defaultStoreSettings 默认配置：沿用安装向导此前的端口默认值（放行防火墙、
// 不建上游），版本列表只展示最新 3 个 tag；Docker Hub tag 取数默认走面板
// 加速站点（国内网络直连不可达），直连仅作兜底。
func defaultStoreSettings() *settingsdata.StoreSettings {
	return &settingsdata.StoreSettings{
		DefaultCreateUpstream:    false,
		DefaultCreateBackendNode: false,
		DefaultOpenFirewall:      true,
		MaxVersionTags:           settingsdata.DefaultStoreMaxVersionTags,
		HubTagPriority:           settingsdata.DefaultStoreHubTagPriority,
	}
}

// StoreSettingsGet 读取当前配置（未加载时从 KV 载入，库不可用时回退默认值）。
func StoreSettingsGet() *settingsdata.StoreSettings {
	storeSettingsMu.RLock()
	cached, loaded := storeSettingsCache, storeSettingsLoaded
	storeSettingsMu.RUnlock()
	if loaded && cached != nil {
		return cached
	}
	storeSettingsMu.Lock()
	defer storeSettingsMu.Unlock()
	if storeSettingsLoaded {
		return storeSettingsCache
	}
	storeSettingsCache = loadStoreSettings()
	storeSettingsLoaded = true
	return storeSettingsCache
}

// loadStoreSettings 从 KV 读取配置；无记录 / 解析失败回退默认值。
func loadStoreSettings() *settingsdata.StoreSettings {
	raw, ok, err := kvrepo.New().GetValue(storeSettingsKVType, storeSettingsKVKey)
	if err != nil || !ok || strings.Compare(strings.TrimSpace(raw), ``) == 0 {
		return defaultStoreSettings()
	}
	cfg := defaultStoreSettings()
	if jerr := json.Unmarshal([]byte(raw), cfg); jerr != nil {
		return defaultStoreSettings()
	}
	normalizeStoreSettings(cfg)
	return cfg
}

// normalizeStoreSettings 收敛脏数据里的版本数量与 tag 取数优先方式
// （旧版本 KV 没有 hub_tag_priority 字段，读到空值按默认走）。
func normalizeStoreSettings(cfg *settingsdata.StoreSettings) {
	cfg.MaxVersionTags = settingsdata.NormalizeStoreMaxVersionTags(cfg.MaxVersionTags)
	cfg.HubTagPriority = settingsdata.NormalizeStoreHubTagPriority(cfg.HubTagPriority)
}

// saveStoreSettings 写入 KV 并刷新内存缓存（热更新）。
func saveStoreSettings(cfg *settingsdata.StoreSettings) error {
	normalizeStoreSettings(cfg)
	cfg.UpdatedAt = time.Now().Unix()
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	err = kvrepo.New().SetValue(storeSettingsKVType, storeSettingsKVKey, string(raw), `json`)
	storeSettingsMu.Lock()
	storeSettingsCache = cfg
	storeSettingsLoaded = true
	storeSettingsMu.Unlock()
	return err
}

// StoreSettingsSave 保存商店设置并返回保存后的配置视图。
func StoreSettingsSave(req *settingsdata.SaveStoreSettingsRequest) (*settingsdata.StoreSettings, error) {
	current := StoreSettingsGet()
	if current == nil {
		current = defaultStoreSettings()
	}
	cfg := *current
	cfg.DefaultCreateUpstream = req.DefaultCreateUpstream
	cfg.DefaultCreateBackendNode = req.DefaultCreateBackendNode
	cfg.DefaultOpenFirewall = req.DefaultOpenFirewall
	cfg.MaxVersionTags = settingsdata.NormalizeStoreMaxVersionTags(req.MaxVersionTags)
	cfg.HubTagPriority = settingsdata.NormalizeStoreHubTagPriority(req.HubTagPriority)
	if err := saveStoreSettings(&cfg); err != nil {
		// 与 login_bg 一致：KV 不可用时缓存已刷新，配置视图仍回给调用方
		return &cfg, err
	}
	return &cfg, nil
}

// ResetStoreSettingsCacheForTest 清空内存缓存，供单测隔离 KV 数据。
func ResetStoreSettingsCacheForTest() {
	storeSettingsMu.Lock()
	storeSettingsCache = nil
	storeSettingsLoaded = false
	storeSettingsMu.Unlock()
}
