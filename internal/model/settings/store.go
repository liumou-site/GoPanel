// store.go 商店设置（系统设置 → 商店设置）的领域结构体。
//
// 配置持久化于框架 KV（system.store_settings），影响安装向导的端口默认值、
// 应用版本 tag 列表的展示数量，以及 Docker Hub 镜像 tag 取数的优先方式
// （面板加速站点 / 直连）。版本数量默认 3、上限 10：列表过长会让
// 用户在一堆历史 tag 里挑错，需要更多版本时由管理员显式调高。
package settings

import "strings"

const (
	// DefaultStoreMaxVersionTags 应用版本列表默认最多展示的 tag 数
	DefaultStoreMaxVersionTags = 3
	// MaxStoreVersionTags 应用版本列表允许展示的 tag 数上限
	MaxStoreVersionTags = 10

	// StoreHubTagPriorityMirrorFirst Docker Hub tag 取数：面板加速站点优先、直连兜底（默认）
	StoreHubTagPriorityMirrorFirst = `mirror_first`
	// StoreHubTagPriorityDirectFirst Docker Hub tag 取数：直连优先、面板加速站点兜底
	StoreHubTagPriorityDirectFirst = `direct_first`
	// StoreHubTagPriorityMirrorOnly Docker Hub tag 取数：只走面板加速站点（不尝试直连）
	StoreHubTagPriorityMirrorOnly = `mirror_only`
	// DefaultStoreHubTagPriority 默认优先方式：国内网络直连 Docker Hub 不可达，
	// 默认走面板加速站点，失败再回落直连（海外部署仍可用）。
	DefaultStoreHubTagPriority = StoreHubTagPriorityMirrorFirst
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
	// HubTagPriority Docker Hub 镜像 tag 取数的优先方式（mirror_first / direct_first /
	// mirror_only）。只影响 Docker Hub 的 tag 查询，认证仓库（CNB 等）始终直连。
	HubTagPriority string `json:"hub_tag_priority"`
	// UpdatedAt 最近一次修改时间（Unix 秒）
	UpdatedAt int64 `json:"updated_at"`
}

// SaveStoreSettingsRequest 保存商店设置的请求体。
type SaveStoreSettingsRequest struct {
	DefaultCreateUpstream    bool   `json:"default_create_upstream"`
	DefaultCreateBackendNode bool   `json:"default_create_backend_node"`
	DefaultOpenFirewall      bool   `json:"default_open_firewall"`
	MaxVersionTags           int    `json:"max_version_tags"`
	HubTagPriority           string `json:"hub_tag_priority"`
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

// NormalizeStoreHubTagPriority 归一化 tag 取数优先方式：未知 / 空值回退默认
// （面板加速站点优先）。前后空白与大小写差异一并收敛，避免前端小写值以外的写法落库。
func NormalizeStoreHubTagPriority(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case StoreHubTagPriorityDirectFirst:
		return StoreHubTagPriorityDirectFirst
	case StoreHubTagPriorityMirrorOnly:
		return StoreHubTagPriorityMirrorOnly
	case StoreHubTagPriorityMirrorFirst:
		return StoreHubTagPriorityMirrorFirst
	default:
		return DefaultStoreHubTagPriority
	}
}
