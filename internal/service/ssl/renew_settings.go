// renew_settings.go 自动续签策略的持久化（两档到期提醒/续签节点）。
//
// 需求：可在「到期前 3 天」与「到期前 7 天」两个节点之间选择。
//   - 选 7 天：到期前 7 天先做一次续签；若失败，进入 3 天节点再重试一次；
//   - 选 3 天：只在到期前 3 天续签。
//
// 配置存放在框架自带 gopanel_kv 表（与安全入口/配置路径同一机制），
// 数据库未就绪时回退默认值，不影响启动。
package ssl

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

// 续签节点取值（到期前 N 天）
const (
	// RenewBefore3Days 到期前 3 天
	RenewBefore3Days = 3
	// RenewBefore7Days 到期前 7 天
	RenewBefore7Days = 7
)

const (
	renewKVKey  = `system.ssl_renew`
	renewKVType = `system`
)

// RenewSettings 自动续签设置
type RenewSettings struct {
	// Enabled 是否启用自动续签
	Enabled bool `json:"enabled"`
	// BeforeDays 主续签节点：3 或 7
	BeforeDays int `json:"before_days"`
	// RetryEnabled 是否启用第二节点兜底重试（BeforeDays=7 时默认开启）
	RetryEnabled bool `json:"retry_enabled"`
	// IntervalMinutes 调度检查周期（分钟，默认 60）
	IntervalMinutes int `json:"interval_minutes"`
	// UpdatedAt 最近一次修改时间（Unix 秒）
	UpdatedAt int64 `json:"updated_at"`
}

// Nodes 返回实际生效的续签节点（升序），供界面展示与调度判断
func (s *RenewSettings) Nodes() []int {
	if s == nil {
		return []int{RenewBefore7Days, RenewBefore3Days}
	}
	if s.BeforeDays == RenewBefore3Days {
		return []int{RenewBefore3Days}
	}
	if s.RetryEnabled {
		return []int{RenewBefore7Days, RenewBefore3Days}
	}
	return []int{RenewBefore7Days}
}

// Normalize 规范化取值
func (s *RenewSettings) Normalize() {
	if s.BeforeDays != RenewBefore3Days && s.BeforeDays != RenewBefore7Days {
		s.BeforeDays = RenewBefore7Days
	}
	if s.IntervalMinutes < 5 {
		s.IntervalMinutes = 60
	}
	if s.IntervalMinutes > 1440 {
		s.IntervalMinutes = 1440
	}
}

var (
	renewMu     sync.RWMutex
	renewCache  *RenewSettings
	renewLoaded bool
)

// defaultRenewSettings 默认策略：开启，到期前 7 天续签，失败后 3 天再试
func defaultRenewSettings() *RenewSettings {
	return &RenewSettings{
		Enabled:         true,
		BeforeDays:      RenewBefore7Days,
		RetryEnabled:    true,
		IntervalMinutes: 60,
	}
}

// loadRenewSettings 从 KV 读取设置
func loadRenewSettings() (*RenewSettings, error) {
	raw, ok, err := kvrepo.New().GetValue(renewKVType, renewKVKey)
	if err != nil {
		return nil, err
	}
	settings := defaultRenewSettings()
	if ok && strings.Compare(raw, ``) != 0 {
		if jerr := json.Unmarshal([]byte(raw), settings); jerr != nil {
			return defaultRenewSettings(), nil
		}
	}
	settings.Normalize()
	return settings, nil
}

// saveRenewSettings 写入 KV 并刷新缓存
func saveRenewSettings(settings *RenewSettings) error {
	settings.Normalize()
	settings.UpdatedAt = time.Now().Unix()
	raw, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	if err = kvrepo.New().SetValue(renewKVType, renewKVKey, string(raw), `json`); err != nil {
		return err
	}
	setRenewCache(settings)
	return nil
}

// setRenewCache 写入内存缓存
func setRenewCache(settings *RenewSettings) {
	renewMu.Lock()
	renewCache = settings
	renewLoaded = true
	renewMu.Unlock()
}

// RenewSettingsGet 读取当前设置（未加载时尝试从 KV 载入，数据库不可用时回退默认值）
func RenewSettingsGet() *RenewSettings {
	renewMu.RLock()
	cached, loaded := renewCache, renewLoaded
	renewMu.RUnlock()
	if loaded && cached != nil {
		return cached
	}
	settings, err := loadRenewSettings()
	if err != nil {
		return defaultRenewSettings()
	}
	setRenewCache(settings)
	return settings
}

// RenewSettingsUpdate 更新设置
func RenewSettingsUpdate(settings *RenewSettings) (*RenewSettings, error) {
	if settings == nil {
		settings = defaultRenewSettings()
	}
	if err := saveRenewSettings(settings); err != nil {
		return nil, err
	}
	return settings, nil
}

// RenewSettingsView 自动续签设置的接口返回结构。
// 与前端 src/api/certificate.ts 的 RenewSettingsInfo 一一对应：
// settings 为设置本体，nodes 为生效的续签节点，label 为节点说明。
type RenewSettingsView struct {
	Settings *RenewSettings `json:"settings"` // 设置本体
	Nodes    []int          `json:"nodes"`    // 生效的续签节点（升序）
	Label    string         `json:"label"`    // 节点说明（如「到期前 7 天 / 3 天」）
}

// NewRenewSettingsView 组装接口返回结构
func NewRenewSettingsView(settings *RenewSettings, label string) *RenewSettingsView {
	if settings == nil {
		settings = RenewSettingsGet()
	}
	return &RenewSettingsView{
		Settings: settings,
		Nodes:    settings.Nodes(),
		Label:    label,
	}
}
