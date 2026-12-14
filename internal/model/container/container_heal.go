// container_heal.go 容器健康自愈策略模型。
package container

// ContainerHealPolicy 单个容器的健康自愈策略：连续 unhealthy 时自动重启，
// 并在滑动窗口内限制重启次数，避免容器反复崩溃把宿主机拖垮。
type ContainerHealPolicy struct {
	ContainerID   string `json:"container_id"`
	Endpoint      string `json:"endpoint,omitempty"`
	Enabled       bool   `json:"enabled"`
	MaxRestarts   int    `json:"max_restarts"`
	WindowMinutes int    `json:"window_minutes"`
	UpdatedAt     int64  `json:"updated_at"`
}

// ContainerHealPolicies KV 持久化集合。
type ContainerHealPolicies struct {
	Items []ContainerHealPolicy `json:"items"`
}
