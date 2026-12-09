// Package aiasset AI 平台资产域的数据模型。
//
// 两层资产：平台（Vendor）描述服务商的接口与默认配置，账户（Config）持有
// 密钥与所选模型；账户的实时连接状态与余额单独一行保存，避免污染账户主表。
package aiasset

import "strings"

// 连接状态取值（ai_account_status.health_status）。
const (
	HealthUnknown = `unknown`
	HealthOK      = `ok`
	HealthSlow    = `slow`
	HealthFailed  = `failed`
)

// 余额接口鉴权方式。
const (
	QuotaAuthBearer = `bearer`
	QuotaAuthRaw    = `raw`
)

// 账户启用状态。
const (
	EnabledOn  = `on`
	EnabledOff = `off`
)

// Platform AI 平台（服务商）。
//
// EnvKey 是安装 AI 应用注入 .env 时 API Key 的变量名（参考 1Panel provider catalog）；
// Models 为 JSON 字符串数组，模型清单可由 /models 实时发现后回写。
type Platform struct {
	Id            uint   `gorm:"primaryKey;column:id" json:"id"`
	Uuid          string `gorm:"column:uuid;size:36;uniqueIndex" json:"uuid"`
	Key           string `gorm:"column:key;size:60;uniqueIndex" json:"key"`
	Name          string `gorm:"column:name;size:100" json:"name"`
	BaseURL       string `gorm:"column:base_url;size:500" json:"base_url"`
	ModelsURL     string `gorm:"column:models_url;size:500" json:"models_url"`
	QuotaURL      string `gorm:"column:quota_url;size:500" json:"quota_url"`
	QuotaAuthType string `gorm:"column:quota_auth_type;size:20" json:"quota_auth_type"`
	EnvKey        string `gorm:"column:env_key;size:60" json:"env_key"`
	APIType       string `gorm:"column:api_type;size:30" json:"api_type"`
	AuthMode      string `gorm:"column:auth_mode;size:20" json:"auth_mode"`
	DefaultModel  string `gorm:"column:default_model;size:100" json:"default_model"`
	Models        string `gorm:"column:models;type:text" json:"models"`
	Icon          string `gorm:"column:icon;size:100" json:"icon"`
	WebsiteURL    string `gorm:"column:website_url;size:500" json:"website_url"`
	APIKeyURL     string `gorm:"column:api_key_url;size:500" json:"api_key_url"`
	Remark        string `gorm:"column:remark;size:255" json:"remark"`
	Builtin       bool   `gorm:"column:builtin" json:"builtin"`
	Sort          uint   `gorm:"column:sort" json:"sort"`
	ModelsSynced  uint   `gorm:"column:models_synced" json:"models_synced"`
	Created       uint   `gorm:"column:created" json:"created"`
	Updated       uint   `gorm:"column:updated" json:"updated"`
}

// TableName 表名。
func (Platform) TableName() string { return `ai_platform` }

// ApplyDefaults 新建平台的默认值。
func (m *Platform) ApplyDefaults() {
	if strings.Compare(m.QuotaAuthType, ``) == 0 {
		m.QuotaAuthType = QuotaAuthBearer
	}
	if strings.Compare(m.APIType, ``) == 0 {
		m.APIType = `openai_completions`
	}
	if strings.Compare(m.AuthMode, ``) == 0 {
		m.AuthMode = `bearer`
	}
	if strings.Compare(m.Models, ``) == 0 {
		m.Models = `[]`
	}
}

// Account AI 平台账户（API Key 为密文，任何 HTTP 响应都不得直接序列化）。
type Account struct {
	Id           uint   `gorm:"primaryKey;column:id" json:"id"`
	Uuid         string `gorm:"column:uuid;size:36;uniqueIndex" json:"uuid"`
	PlatformUuid string `gorm:"column:platform_uuid;size:36;index" json:"platform_uuid"`
	Name         string `gorm:"column:name;size:100" json:"name"`
	APIKey       string `gorm:"column:api_key;size:2048" json:"-"`
	KeyMask      string `gorm:"column:key_mask;size:100" json:"key_mask"`
	BaseURL      string `gorm:"column:base_url;size:500" json:"base_url"`
	QuotaURL     string `gorm:"column:quota_url;size:500" json:"quota_url"`
	Model        string `gorm:"column:model;size:100" json:"model"`
	VerifyModel  string `gorm:"column:verify_model;size:100" json:"verify_model"`
	Verified     bool   `gorm:"column:verified" json:"verified"`
	Enabled      string `gorm:"column:enabled;size:10" json:"enabled"`
	Remark       string `gorm:"column:remark;size:255" json:"remark"`
	Created      uint   `gorm:"column:created" json:"created"`
	Updated      uint   `gorm:"column:updated" json:"updated"`
}

// TableName 表名。
func (Account) TableName() string { return `ai_account` }

// ApplyDefaults 新建账户的默认值。
func (m *Account) ApplyDefaults() {
	if strings.Compare(m.Enabled, ``) == 0 {
		m.Enabled = EnabledOn
	}
}

// AccountStatus 账户最近一次连接检测与余额查询结果（每账户一行）。
type AccountStatus struct {
	Id               uint    `gorm:"primaryKey;column:id" json:"id"`
	AccountUuid      string  `gorm:"column:account_uuid;size:36;uniqueIndex" json:"account_uuid"`
	HealthStatus     string  `gorm:"column:health_status;size:20" json:"health_status"`
	KeyValid         bool    `gorm:"column:key_valid" json:"key_valid"`
	ResponseMs       int64   `gorm:"column:response_ms" json:"response_ms"`
	HTTPStatus       int     `gorm:"column:http_status" json:"http_status"`
	Message          string  `gorm:"column:message;size:500" json:"message"`
	CheckedAt        uint    `gorm:"column:checked_at" json:"checked_at"`
	ConsecutiveFails int     `gorm:"column:consecutive_fails" json:"consecutive_fails"`
	HasQuota         bool    `gorm:"column:has_quota" json:"has_quota"`
	TotalGranted     float64 `gorm:"column:total_granted" json:"total_granted"`
	TotalUsed        float64 `gorm:"column:total_used" json:"total_used"`
	TotalAvailable   float64 `gorm:"column:total_available" json:"total_available"`
	Currency         string  `gorm:"column:currency;size:20" json:"currency"`
	AccountType      string  `gorm:"column:account_type;size:50" json:"account_type"`
	QuotaCheckedAt   uint    `gorm:"column:quota_checked_at" json:"quota_checked_at"`
	QuotaMessage     string  `gorm:"column:quota_message;size:500" json:"quota_message"`
}

// TableName 表名。
func (AccountStatus) TableName() string { return `ai_account_status` }
