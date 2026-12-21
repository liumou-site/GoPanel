// Package aiassistant AI 运维助手域的数据模型。
//
// 配置以单个 gopanel_kv 键保存 JSON（多组服务商配置 + 当前启用项），
// API Key 仅以 secret 密文形态落库，接口层统一通过 View 结构返回脱敏视图。
package aiassistant

import "strings"

// Provider AI 服务商类型。
type Provider string

const (
	// ProviderDeepSeek DeepSeek 官方（模型清单由官方 /models 获取）
	ProviderDeepSeek Provider = `deepseek`
	// ProviderXiaomi 小米 MiMo 官方（模型清单由官方 /models 获取）
	ProviderXiaomi Provider = `xiaomi`
	// ProviderCustom 自定义服务地址（兼容中转/代理，模型名由用户手填）
	ProviderCustom Provider = `custom`
)

// 官方服务商的固定地址：前端只读展示，后端按 provider 强制覆盖，不接受手填。
const (
	DeepSeekBaseURL = `https://api.deepseek.com`
	XiaomiBaseURL   = `https://api.xiaomimimo.com/v1`
	// ModelModeSelect 模型从官方清单下拉选择
	ModelModeSelect = `select`
	// ModelModeManual 模型名由用户手动填写
	ModelModeManual = `manual`
)

// KV 存储坐标：配置类数据统一走 gopanel_kv，不新增迁移表。
const (
	KVType = `aiassistant`
	KVKey  = `config`
)

// AiConfig 一组服务商配置（KV 内持久化结构）。
//
// APIKey 字段保存的是 enc:v2 密文，任何 HTTP 响应都不得直接序列化本结构，
// 必须经 ConfigView 转换后返回。
type AiConfig struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Provider  Provider `json:"provider"`
	BaseURL   string   `json:"base_url"`
	Model     string   `json:"model"`
	APIKey    string   `json:"api_key"`
	KeyMask   string   `json:"key_mask"`
	UpdatedAt int64    `json:"updated_at"`
}

// ConfigStore KV 中的完整配置集合。
type ConfigStore struct {
	Items    []*AiConfig `json:"items"`
	ActiveID string      `json:"active_id"`
}

// Clone 返回深拷贝，避免内存缓存被外部就地修改后绕过持久化。
func (s *ConfigStore) Clone() *ConfigStore {
	if s == nil {
		return &ConfigStore{Items: []*AiConfig{}}
	}
	out := &ConfigStore{ActiveID: s.ActiveID, Items: make([]*AiConfig, 0, len(s.Items))}
	for _, item := range s.Items {
		if item == nil {
			continue
		}
		copied := *item
		out.Items = append(out.Items, &copied)
	}
	return out
}

// Find 按 ID 查找配置；未找到返回 nil。
func (s *ConfigStore) Find(id string) *AiConfig {
	if s == nil {
		return nil
	}
	for _, item := range s.Items {
		if item != nil && strings.Compare(item.ID, id) == 0 {
			return item
		}
	}
	return nil
}

// Active 返回当前启用的配置；未设置启用项时回退第一组。
func (s *ConfigStore) Active() *AiConfig {
	if s == nil || len(s.Items) == 0 {
		return nil
	}
	if cfg := s.Find(s.ActiveID); cfg != nil {
		return cfg
	}
	return s.Items[0]
}
