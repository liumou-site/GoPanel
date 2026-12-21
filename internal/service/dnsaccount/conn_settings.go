// conn_settings.go 后台定时连接检测的策略持久化。
//
// 配置存放在框架自带 gopanel_kv 表（key `system.dns_conn_check`，与安全入口 /
// 自动续签 `system.ssl_renew` 同一机制），数据库未就绪时回退默认值，不影响启动。
package dnsaccount

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

const (
	connCheckKVKey  = `system.dns_conn_check`
	connCheckKVType = `system`
)

// 定时检测周期约束（分钟）
const (
	connCheckMinInterval = 5
	connCheckMaxInterval = 1440
	connCheckInterval    = 60
)

// ConnCheckSettings 连接检测设置
type ConnCheckSettings struct {
	Enabled         bool  `json:"enabled"`          // 是否启用后台定时检测
	IntervalMinutes int   `json:"interval_minutes"` // 检测周期（分钟，5~1440）
	UpdatedAt       int64 `json:"updated_at"`       // 最近一次修改时间（Unix 秒）
}

// Normalize 规范化取值
func (s *ConnCheckSettings) Normalize() {
	if s.IntervalMinutes < connCheckMinInterval {
		s.IntervalMinutes = connCheckInterval
	}
	if s.IntervalMinutes > connCheckMaxInterval {
		s.IntervalMinutes = connCheckMaxInterval
	}
}

var (
	connCheckMu     sync.RWMutex
	connCheckCache  *ConnCheckSettings
	connCheckLoaded bool
)

// defaultConnCheckSettings 默认策略：不开启定时检测，周期 60 分钟。
//
// 默认关闭的原因：定时检测会周期性消耗厂商 API 配额，需用户显式开启。
func defaultConnCheckSettings() *ConnCheckSettings {
	return &ConnCheckSettings{Enabled: false, IntervalMinutes: connCheckInterval}
}

// ConnCheckSettingsGet 读取当前设置（未加载时尝试从 KV 载入，数据库不可用时回退默认值）
func ConnCheckSettingsGet() *ConnCheckSettings {
	connCheckMu.RLock()
	cached, loaded := connCheckCache, connCheckLoaded
	connCheckMu.RUnlock()
	if loaded && cached != nil {
		return cached
	}
	settings := defaultConnCheckSettings()
	raw, ok, err := kvrepo.New().GetValue(connCheckKVType, connCheckKVKey)
	if err == nil && ok && strings.Compare(raw, ``) != 0 {
		if jerr := json.Unmarshal([]byte(raw), settings); jerr != nil {
			settings = defaultConnCheckSettings()
		}
	}
	settings.Normalize()
	setConnCheckCache(settings)
	return settings
}

// ConnCheckSettingsUpdate 更新设置并落库
func ConnCheckSettingsUpdate(settings *ConnCheckSettings) (*ConnCheckSettings, error) {
	if settings == nil {
		settings = defaultConnCheckSettings()
	}
	settings.Normalize()
	settings.UpdatedAt = time.Now().Unix()
	raw, err := json.Marshal(settings)
	if err != nil {
		return nil, err
	}
	if err = kvrepo.New().SetValue(connCheckKVType, connCheckKVKey, string(raw), `json`); err != nil {
		return nil, err
	}
	setConnCheckCache(settings)
	return settings, nil
}

// setConnCheckCache 写入内存缓存
func setConnCheckCache(settings *ConnCheckSettings) {
	connCheckMu.Lock()
	connCheckCache = settings
	connCheckLoaded = true
	connCheckMu.Unlock()
}

// ResetConnCheckCacheForTest 测试辅助：清空设置缓存
func ResetConnCheckCacheForTest() {
	connCheckMu.Lock()
	connCheckCache, connCheckLoaded = nil, false
	connCheckMu.Unlock()
}
