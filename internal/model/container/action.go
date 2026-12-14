// action.go 容器生命周期与运行规格变更的请求模型。
//
// 读写分离：container_action 只做启停/暂停/终止；container_update 只改可以
// 在线生效的 CPU、内存与重启策略。端口、环境变量、挂载、网络等不可热更新
// 字段必须走重建流程，不在这里混入。
package container

// ContainerActionOptions 容器生命周期动作参数。
type ContainerActionOptions struct {
	// Ref 容器 ID 或名称。
	Ref string `json:"id"`
	// Action start / stop / restart / pause / unpause / kill / remove。
	Action string `json:"action"`
	// TimeoutSeconds 停止等待秒数；0 表示使用引擎默认，-1 表示不强制超时。
	TimeoutSeconds int `json:"timeout_seconds,omitempty"`
	// Signal 停止或 kill 时发送的信号；留空使用引擎默认。
	Signal string `json:"signal,omitempty"`
}

// ContainerUpdateOptions 容器运行规格在线变更参数。
//
// 指针字段为 nil 表示本次不修改；CPU 与内存使用 0 表示取消限制。
type ContainerUpdateOptions struct {
	// Ref 容器 ID 或名称。
	Ref string `json:"id"`
	// NanoCPUs CPU 核数上限；0 表示不限。
	NanoCPUs *float64 `json:"nano_cpus,omitempty"`
	// MemoryBytes 内存上限字节数；0 表示不限。
	MemoryBytes *int64 `json:"memory_bytes,omitempty"`
	// MemorySwapBytes 内存 + swap 上限字节数；0 表示不限。
	MemorySwapBytes *int64 `json:"memory_swap_bytes,omitempty"`
	// RestartPolicy no / always / on-failure / unless-stopped；留空不修改。
	RestartPolicy string `json:"restart_policy,omitempty"`
}

// ContainerUpdateResult 在线更新结果。
type ContainerUpdateResult struct {
	// Warnings 引擎返回的告警（例如部分 cgroup 参数未生效）。
	Warnings []string `json:"warnings,omitempty"`
}
