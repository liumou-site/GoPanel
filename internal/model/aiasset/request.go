package aiasset

// SavePlatformRequest 新增/编辑平台。Uuid 为空表示新增；内置平台允许编辑。
type SavePlatformRequest struct {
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
	Sort          uint     `json:"sort"`
}

// ProbeModelsRequest 实时拉取官方模型清单（只读，不落库）。
// APIKey 留空时复用 AccountUuid 指向账户已保存的密钥（编辑态取候选模型用）。
type ProbeModelsRequest struct {
	AccountUuid string `json:"account_uuid"`
	APIKey      string `json:"api_key"`
	BaseURL     string `json:"base_url"`
}

// SaveAccountRequest 新增/编辑账户。APIKey 留空沿用已保存的密钥。
type SaveAccountRequest struct {
	Uuid         string `json:"uuid"`
	PlatformUuid string `json:"platform_uuid"`
	Name         string `json:"name"`
	APIKey       string `json:"api_key"`
	BaseURL      string `json:"base_url"`
	QuotaURL     string `json:"quota_url"`
	Model        string `json:"model"`
	Remark       string `json:"remark"`
	Enabled      string `json:"enabled"`
}

// AccountQuery 账户列表筛选。
type AccountQuery struct {
	Keyword      string `json:"keyword"`
	PlatformUuid string `json:"platform_uuid"`
	VerifiedOnly bool   `json:"verified_only"`
}

// BindingRequest 运维助手绑定账户。AccountUuid 为空表示解除绑定。
type BindingRequest struct {
	AccountUuid string `json:"account_uuid"`
}

// RefreshKind 刷新类型：all=连接+余额，health=仅连接，quota=仅余额。
type RefreshKind string

const (
	RefreshAll    RefreshKind = `all`
	RefreshHealth RefreshKind = `health`
	RefreshQuota  RefreshKind = `quota`
)
