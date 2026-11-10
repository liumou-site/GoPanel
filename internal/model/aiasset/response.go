package aiasset

// PlatformView 平台脱敏视图。
type PlatformView struct {
	Uuid          string   `json:"uuid"`
	Key           string   `json:"key"`
	Name          string   `json:"name"`
	BaseURL       string   `json:"base_url"`
	ModelsURL     string   `json:"models_url"`
	QuotaURL      string   `json:"quota_url"`
	QuotaAuthType string   `json:"quota_auth_type"`
	EnvKey        string   `json:"env_key"`
	APIType       string   `json:"api_type"`
	AuthMode      string   `json:"auth_mode"`
	DefaultModel  string   `json:"default_model"`
	Models        []string `json:"models"`
	Icon          string   `json:"icon"`
	WebsiteURL    string   `json:"website_url"`
	APIKeyURL     string   `json:"api_key_url"`
	Remark        string   `json:"remark"`
	Builtin       bool     `json:"builtin"`
	Sort          uint     `json:"sort"`
	ModelsSynced  uint     `json:"models_synced"`
	AccountCount  int64    `json:"account_count"`
}

// AccountStatusView 列表展示的连接状态与余额（绝不含密钥）。
type AccountStatusView struct {
	HealthStatus     string  `json:"health_status"`
	KeyValid         bool    `json:"key_valid"`
	ResponseMs       int64   `json:"response_ms"`
	HTTPStatus       int     `json:"http_status"`
	Message          string  `json:"message"`
	CheckedAt        uint    `json:"checked_at"`
	ConsecutiveFails int     `json:"consecutive_fails"`
	HasQuota         bool    `json:"has_quota"`
	TotalGranted     float64 `json:"total_granted"`
	TotalUsed        float64 `json:"total_used"`
	TotalAvailable   float64 `json:"total_available"`
	Currency         string  `json:"currency"`
	AccountType      string  `json:"account_type"`
	QuotaCheckedAt   uint    `json:"quota_checked_at"`
	QuotaMessage     string  `json:"quota_message"`
}

// AccountView 账户脱敏视图。
type AccountView struct {
	Uuid         string             `json:"uuid"`
	PlatformUuid string             `json:"platform_uuid"`
	PlatformName string             `json:"platform_name"`
	PlatformKey  string             `json:"platform_key"`
	EnvKey       string             `json:"env_key"`
	Name         string             `json:"name"`
	KeyMask      string             `json:"key_mask"`
	HasKey       bool               `json:"has_key"`
	BaseURL      string             `json:"base_url"`
	QuotaURL     string             `json:"quota_url"`
	Model        string             `json:"model"`
	Verified     bool               `json:"verified"`
	Enabled      string             `json:"enabled"`
	Remark       string             `json:"remark"`
	Updated      uint               `json:"updated"`
	Status       *AccountStatusView `json:"status,omitempty"`
}

// BindingView 运维助手当前绑定账户。
type BindingView struct {
	AccountUuid string       `json:"account_uuid"`
	Account     *AccountView `json:"account,omitempty"`
}

// RefreshSummary 一次批量刷新的汇总。
type RefreshSummary struct {
	Total   int `json:"total"`
	Success int `json:"success"`
	Failed  int `json:"failed"`
}
