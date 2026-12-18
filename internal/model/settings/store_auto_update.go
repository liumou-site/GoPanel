// store_auto_update.go 应用自动更新设置与运行记录模型。
//
// 基于现有「已安装应用更新检测」能力：后台按周期扫描可更新应用，
// 自动调用一键更新（UpgradeStore）完成升级，状态写入运行记录供前端展示。
package settings

const (
	// DefaultStoreAutoUpdateInterval 默认自动更新检查周期（分钟，6 小时）。
	DefaultStoreAutoUpdateInterval = 360
	// MinStoreAutoUpdateInterval 最小周期（分钟）。
	MinStoreAutoUpdateInterval = 5
	// MaxStoreAutoUpdateInterval 最大周期（分钟，7 天）。
	MaxStoreAutoUpdateInterval = 7 * 24 * 60
)

// StoreAutoUpdateSettings 应用自动更新设置（KV system.store_auto_update）。
type StoreAutoUpdateSettings struct {
	Enabled         bool  `json:"enabled"`
	IntervalMinutes int   `json:"interval_minutes"`
	UpdatedAt       int64 `json:"updated_at"`
}

// SaveStoreAutoUpdateRequest 保存应用自动更新设置请求。
type SaveStoreAutoUpdateRequest struct {
	Enabled         bool `json:"enabled"`
	IntervalMinutes int  `json:"interval_minutes"`
}

// StoreAutoUpdateRecord 最近一次自动更新运行结果。
type StoreAutoUpdateRecord struct {
	StartedAt  int64    `json:"started_at"`
	FinishedAt int64    `json:"finished_at"`
	Trigger    string   `json:"trigger"`
	Checked    int      `json:"checked"`
	Upgradable int      `json:"upgradable"`
	Upgraded   []string `json:"upgraded"`
	Skipped    []string `json:"skipped"`
	Failed     []string `json:"failed"`
	TaskID     string   `json:"task_id"`
	Message    string   `json:"message"`
}

// NormalizeStoreAutoUpdateSettings 归一化自动更新设置。
func NormalizeStoreAutoUpdateSettings(cfg *StoreAutoUpdateSettings) {
	if cfg == nil {
		return
	}
	if cfg.IntervalMinutes <= 0 {
		cfg.IntervalMinutes = DefaultStoreAutoUpdateInterval
	}
	if cfg.IntervalMinutes < MinStoreAutoUpdateInterval {
		cfg.IntervalMinutes = MinStoreAutoUpdateInterval
	}
	if cfg.IntervalMinutes > MaxStoreAutoUpdateInterval {
		cfg.IntervalMinutes = MaxStoreAutoUpdateInterval
	}
}
