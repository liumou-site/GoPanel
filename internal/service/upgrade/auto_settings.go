// auto_settings.go 闲时自动更新设置：配置持久化（KV system.upgrade_auto）+ 进程内缓存。
//
// 与通道选择（channel.go）同域：首次读取从 KV 载入，保存后立刻刷新缓存，
// 闲时调度器无需重启即可拿到新开关 / 新窗口。KV 不可用时保留内存值并回吐错误。
// 配置导入导出（service/settings/transfer.go）引用本包，故本包不反向依赖
// settings 服务，避免 import cycle。
package upgrade

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"

	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

const (
	upgradeAutoKVKey  = `system.upgrade_auto`
	upgradeAutoKVType = `system`
)

var (
	upgradeAutoMu     sync.RWMutex
	upgradeAutoCache  *upgradedata.UpgradeAutoSettings
	upgradeAutoLoaded bool
)

// defaultUpgradeAutoSettings 默认配置：默认关闭，窗口 00:00-06:00（系统闲时）。
func defaultUpgradeAutoSettings() *upgradedata.UpgradeAutoSettings {
	return &upgradedata.UpgradeAutoSettings{
		Enabled:     false,
		WindowStart: upgradedata.DefaultUpgradeAutoWindowStart,
		WindowEnd:   upgradedata.DefaultUpgradeAutoWindowEnd,
	}
}

// UpgradeAutoSettingsGet 读取当前设置（未加载时从 KV 载入，库不可用时回退默认值）。
func UpgradeAutoSettingsGet() *upgradedata.UpgradeAutoSettings {
	upgradeAutoMu.RLock()
	cached, loaded := upgradeAutoCache, upgradeAutoLoaded
	upgradeAutoMu.RUnlock()
	if loaded && cached != nil {
		return cached
	}
	upgradeAutoMu.Lock()
	defer upgradeAutoMu.Unlock()
	if upgradeAutoLoaded {
		return upgradeAutoCache
	}
	upgradeAutoCache = loadUpgradeAutoSettings()
	upgradeAutoLoaded = true
	return upgradeAutoCache
}

// loadUpgradeAutoSettings 从 KV 读取设置；无记录 / 解析失败回退默认值。
func loadUpgradeAutoSettings() *upgradedata.UpgradeAutoSettings {
	raw, ok, err := kvrepo.New().GetValue(upgradeAutoKVType, upgradeAutoKVKey)
	if err != nil || !ok || strings.Compare(strings.TrimSpace(raw), ``) == 0 {
		return defaultUpgradeAutoSettings()
	}
	cfg := defaultUpgradeAutoSettings()
	if jerr := json.Unmarshal([]byte(raw), cfg); jerr != nil {
		return defaultUpgradeAutoSettings()
	}
	normalizeUpgradeAutoSettings(cfg)
	return cfg
}

// normalizeUpgradeAutoSettings 收敛脏数据里的检测窗口
// （KV 里缺字段时 JSON 反序列化为空值，统一按默认值收敛）。
func normalizeUpgradeAutoSettings(cfg *upgradedata.UpgradeAutoSettings) {
	cfg.WindowStart, cfg.WindowEnd = upgradedata.NormalizeUpgradeAutoWindow(cfg.WindowStart, cfg.WindowEnd)
}

// saveUpgradeAutoSettings 写入 KV 并刷新内存缓存（热更新）。
func saveUpgradeAutoSettings(cfg *upgradedata.UpgradeAutoSettings) error {
	normalizeUpgradeAutoSettings(cfg)
	cfg.UpdatedAt = time.Now().Unix()
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	err = kvrepo.New().SetValue(upgradeAutoKVType, upgradeAutoKVKey, string(raw), `json`)
	upgradeAutoMu.Lock()
	upgradeAutoCache = cfg
	upgradeAutoLoaded = true
	upgradeAutoMu.Unlock()
	return err
}

// UpgradeAutoSettingsSave 保存闲时自动更新设置并返回保存后的配置视图。
func UpgradeAutoSettingsSave(req *upgradedata.SaveUpgradeAutoSettingsRequest) (*upgradedata.UpgradeAutoSettings, error) {
	current := UpgradeAutoSettingsGet()
	if current == nil {
		current = defaultUpgradeAutoSettings()
	}
	cfg := *current
	cfg.Enabled = req.Enabled
	cfg.WindowStart, cfg.WindowEnd = upgradedata.NormalizeUpgradeAutoWindow(req.WindowStart, req.WindowEnd)
	if err := saveUpgradeAutoSettings(&cfg); err != nil {
		// KV 不可用时缓存已刷新，配置视图仍回给调用方
		return &cfg, err
	}
	return &cfg, nil
}

// ResetUpgradeAutoSettingsCacheForTest 清空内存缓存，供单测隔离 KV 数据。
func ResetUpgradeAutoSettingsCacheForTest() {
	upgradeAutoMu.Lock()
	upgradeAutoCache = nil
	upgradeAutoLoaded = false
	upgradeAutoMu.Unlock()
}
