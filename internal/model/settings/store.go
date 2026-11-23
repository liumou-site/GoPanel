// store.go 商店设置（系统设置 → 商店设置）的领域结构体。
//
// 配置持久化于框架 KV（system.store_settings），影响安装向导的端口默认值
// 与应用版本 tag 列表的展示数量。版本数量默认 3、上限 10：列表过长会让
// 用户在一堆历史 tag 里挑错，需要更多版本时由管理员显式调高。
package settings

const (
	// DefaultStoreMaxVersionTags 应用版本列表默认最多展示的 tag 数
	DefaultStoreMaxVersionTags = 3
	// MaxStoreVersionTags 应用版本列表允许展示的 tag 数上限
	MaxStoreVersionTags = 10
)

// StoreSettings 商店设置（保存于 KV system.store_settings）。
type StoreSettings struct {
	// DefaultCreateUpstream 安装端口是否默认勾选「创建上游」（与后端节点是两个独立资产）
	DefaultCreateUpstream bool `json:"default_create_upstream"`
	// DefaultCreateBackendNode 安装端口是否默认勾选「创建后端节点」
	DefaultCreateBackendNode bool `json:"default_create_backend_node"`
	// DefaultOpenFirewall 安装端口是否默认勾选「同步开放防火墙」
	DefaultOpenFirewall bool `json:"default_open_firewall"`
	// MaxVersionTags 应用版本列表最多展示的 tag 数（1-10）
	MaxVersionTags int `json:"max_version_tags"`
	// UpdatedAt 最近一次修改时间（Unix 秒）
	UpdatedAt int64 `json:"updated_at"`
}

// SaveStoreSettingsRequest 保存商店设置的请求体。
type SaveStoreSettingsRequest struct {
	DefaultCreateUpstream    bool `json:"default_create_upstream"`
	DefaultCreateBackendNode bool `json:"default_create_backend_node"`
	DefaultOpenFirewall      bool `json:"default_open_firewall"`
	MaxVersionTags           int  `json:"max_version_tags"`
}

// NormalizeStoreMaxVersionTags 归一化版本展示数量：非正数回退默认值，超过上限收敛到 10。
func NormalizeStoreMaxVersionTags(value int) int {
	if value <= 0 {
		return DefaultStoreMaxVersionTags
	}
	if value > MaxStoreVersionTags {
		return MaxStoreVersionTags
	}
	return value
}
