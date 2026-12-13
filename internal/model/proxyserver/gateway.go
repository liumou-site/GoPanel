// gateway.go 网站详情页展示的 Web 网关服务信息。
//
// 只描述“服务本身”的版本、运行方式与进程性能，不包含站点业务指标；
// 站点绑定、上游节点等仍由反向代理模块负责，避免跨职责。
package proxyserverdata

// GatewayDetail 网站当前落盘目标服务的详情与性能快照。
type GatewayDetail struct {
	Key         string `json:"key"`
	Kind        string `json:"kind"`
	DisplayName string `json:"display_name"`
	RunMode     string `json:"run_mode"`
	Unit        string `json:"unit,omitempty"`
	Container   string `json:"container,omitempty"`
	ContainerID string `json:"container_id,omitempty"`
	NetworkMode string `json:"network_mode,omitempty"`
	ConfDir     string `json:"conf_dir,omitempty"`
	Version     string `json:"version,omitempty"`
	Installed   bool   `json:"installed"`
	Running     bool   `json:"running"`
	Writable    bool   `json:"writable"`

	// PID 主进程 ID（native 为 systemd MainPID，docker 为容器 init PID）。
	PID int `json:"pid,omitempty"`
	// CPUPercent 进程树平均 CPU 使用率（100% = 一个逻辑核）。
	CPUPercent float64 `json:"cpu_percent"`
	// MemoryRSSBytes 进程树常驻内存合计。
	MemoryRSSBytes int64 `json:"memory_rss_bytes"`
	// ProcessCount 进程树进程数；WorkerCount 为除主进程外的子进程数。
	ProcessCount int `json:"process_count"`
	WorkerCount  int `json:"worker_count"`
	// ThreadCount 进程树线程合计。
	ThreadCount int `json:"thread_count"`
	// UptimeSeconds 主进程已运行秒数。
	UptimeSeconds int64 `json:"uptime_seconds"`
	// Connections 宿主网络下监听端口的 ESTABLISHED 连接数（不适用时为 0）。
	Connections int `json:"connections"`
	// CollectedAt Unix 秒。
	CollectedAt int64 `json:"collected_at"`
	// MetricsAvailable 是否成功采集到进程级性能数据。
	MetricsAvailable bool   `json:"metrics_available"`
	MetricsError     string `json:"metrics_error,omitempty"`
	Warning          string `json:"warning,omitempty"`
}
