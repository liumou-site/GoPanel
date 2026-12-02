// Package container LXC 镜像源设置的领域结构体。
//
// 标准 LXC 通过 download 模板从镜像站拉取 rootfs；镜像站地址持久化于
// KV（key `system.lxc_image_mirror`），只作用于面板发起的 LXC 镜像拉取与
// 容器创建，不修改宿主机的 lxc 配置。
package container

// LXCMirrorPreset 预置的 LXC 镜像站（国内高校/教育网镜像）。
type LXCMirrorPreset struct {
	Label string `json:"label"`
	URL   string `json:"url"`
	Note  string `json:"note"`
}

// LXCMirrorSettings LXC 镜像源设置。
type LXCMirrorSettings struct {
	// Mirror 当前镜像站完整地址（https://host/path）。
	Mirror string `json:"mirror"`
	// Default 未手动配置时使用的默认镜像站。
	Default string `json:"default"`
	// Presets 预置的国内高校镜像站列表。
	Presets []LXCMirrorPreset `json:"presets"`
	// UpdatedAt 最近一次修改时间（Unix 秒，0=从未保存）。
	UpdatedAt int64 `json:"updated_at"`
}

// SaveLXCMirrorRequest 保存 LXC 镜像源的请求体。
type SaveLXCMirrorRequest struct {
	Mirror string `json:"mirror"`
}

// LXCMirrorCheckResult 镜像站连通性检测结果。
type LXCMirrorCheckResult struct {
	Reachable bool   `json:"reachable"`
	Mirror    string `json:"mirror"`
	LatencyMS int64  `json:"latency_ms"`
	Images    int    `json:"images"`
	Message   string `json:"message,omitempty"`
}
