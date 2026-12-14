// health.go 容器健康检查与引擎事件模型。
package container

// ContainerHealthResult 一次健康检查结果（Docker HealthcheckResult）。
type ContainerHealthResult struct {
	// Start 探测开始时间（RFC3339）。
	Start string `json:"start"`
	// End 探测结束时间（RFC3339）。
	End string `json:"end"`
	// ExitCode 0=健康，1/2=不健康，其他=探测执行失败。
	ExitCode int `json:"exit_code"`
	// Output 探测命令输出（截断到合理长度）。
	Output string `json:"output"`
}

// ContainerHealth 容器健康检查摘要。
type ContainerHealth struct {
	// Status none / starting / healthy / unhealthy。
	Status string `json:"status"`
	// FailingStreak 连续失败次数。
	FailingStreak int `json:"failing_streak"`
	// Log 最近若干次探测结果（旧→新）。
	Log []ContainerHealthResult `json:"log"`
}

// ContainerEvent 一条 Docker Engine 事件。
type ContainerEvent struct {
	// Time 事件时间（Unix 秒）。
	Time int64 `json:"time"`
	// TimeNano 事件时间（Unix 纳秒，用于同秒排序）。
	TimeNano int64 `json:"time_nano"`
	// Type 事件类型（container/image/network/volume/daemon）。
	Type string `json:"type"`
	// Action 事件动作（start/die/oom/health_status 等）。
	Action string `json:"action"`
	// ActorID 对象 ID。
	ActorID string `json:"actor_id"`
	// ActorName 对象名称（容器名 / 镜像引用等）。
	ActorName string `json:"actor_name"`
	// Attributes 事件属性（含 health_status 等附加信息）。
	Attributes map[string]string `json:"attributes,omitempty"`
	// Engine 事件所属引擎类型。
	Engine string `json:"engine,omitempty"`
}
