// registry_check_settings.go 镜像仓库连接定时检测设置。
//
// 与 DNS 账号连接检测同一套持久化方式：KV key `system.registry_check`，
// 数据库未就绪时回退默认值，不影响面板启动。默认关闭，由用户在镜像仓库
// 页面显式开启，避免无意中周期性访问外部仓库。
package container

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

const (
	registryCheckKVKey  = `system.registry_check`
	registryCheckKVType = `system`
)

// 定时检测周期约束（分钟）
const (
	registryCheckMinInterval = 5
	registryCheckMaxInterval = 1440
	registryCheckInterval    = 60
)

// RegistryCheckSettings 镜像仓库连接后台检测设置。
type RegistryCheckSettings struct {
	Enabled         bool  `json:"enabled"`          // 是否启用后台定时检测
	IntervalMinutes int   `json:"interval_minutes"` // 检测周期（分钟，5~1440）
	UpdatedAt       int64 `json:"updated_at"`       // 最近一次修改时间（Unix 秒）
}

// Normalize 规范化取值。
func (s *RegistryCheckSettings) Normalize() {
	if s.IntervalMinutes <= 0 {
		s.IntervalMinutes = registryCheckInterval
		return
	}
	if s.IntervalMinutes < registryCheckMinInterval {
		s.IntervalMinutes = registryCheckMinInterval
	}
	if s.IntervalMinutes > registryCheckMaxInterval {
		s.IntervalMinutes = registryCheckMaxInterval
	}
}

var (
	registryCheckMu     sync.RWMutex
	registryCheckCache  *RegistryCheckSettings
	registryCheckLoaded bool
)

// defaultRegistryCheckSettings 默认策略：不开启定时检测，周期 60 分钟。
func defaultRegistryCheckSettings() *RegistryCheckSettings {
	return &RegistryCheckSettings{Enabled: false, IntervalMinutes: registryCheckInterval}
}

// RegistryCheckSettingsGet 读取当前设置（未加载时尝试从 KV 载入，数据库不可用时回退默认值）。
func RegistryCheckSettingsGet() *RegistryCheckSettings {
	registryCheckMu.RLock()
	cached, loaded := registryCheckCache, registryCheckLoaded
	registryCheckMu.RUnlock()
	if loaded && cached != nil {
		return cached
	}
	settings := defaultRegistryCheckSettings()
	raw, ok, err := kvrepo.New().GetValue(registryCheckKVType, registryCheckKVKey)
	if err == nil && ok && strings.Compare(raw, ``) != 0 {
		if jerr := json.Unmarshal([]byte(raw), settings); jerr != nil {
			settings = defaultRegistryCheckSettings()
		}
	}
	settings.Normalize()
	setRegistryCheckCache(settings)
	return settings
}

// RegistryCheckSettingsUpdate 更新设置并落库。
func RegistryCheckSettingsUpdate(settings *RegistryCheckSettings) (*RegistryCheckSettings, error) {
	if settings == nil {
		settings = defaultRegistryCheckSettings()
	}
	settings.Normalize()
	settings.UpdatedAt = time.Now().Unix()
	raw, err := json.Marshal(settings)
	if err != nil {
		return nil, err
	}
	if err = kvrepo.New().SetValue(registryCheckKVType, registryCheckKVKey, string(raw), `json`); err != nil {
		return nil, err
	}
	setRegistryCheckCache(settings)
	return settings, nil
}

// setRegistryCheckCache 写入内存缓存。
func setRegistryCheckCache(settings *RegistryCheckSettings) {
	registryCheckMu.Lock()
	registryCheckCache = settings
	registryCheckLoaded = true
	registryCheckMu.Unlock()
}

// ResetRegistryCheckCacheForTest 测试辅助：清空设置缓存。
func ResetRegistryCheckCacheForTest() {
	registryCheckMu.Lock()
	registryCheckCache, registryCheckLoaded = nil, false
	registryCheckMu.Unlock()
}
