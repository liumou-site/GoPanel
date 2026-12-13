// lxc_resource.go LXC 容器 CPU / 内存规格的模型与标签约定。
//
// 规格来源是容器 config 中的 cgroup2 键；运行态使用率来自 LXC payload cgroup。
// 这里只放数据结构与跨层共享的标签名，读写与热更新由 lxcapi 服务负责。
package container

// LXC 资源标签：写入 Docker Inspect / Summary 的 Labels，列表与详情据此
// 还原规格，避免为了展示几个数字再跑一次 Inspect。
const (
	LabelLXCCPUCores        = `gopanel.cpu_cores`
	LabelLXCMemoryBytes     = `gopanel.memory_bytes`
	LabelLXCMemorySwapBytes = `gopanel.memory_swap_bytes`
)

// LXCResourceInfo LXC 容器 CPU / 内存规格与当前使用量。
type LXCResourceInfo struct {
	Name string `json:"name"`
	// CPUCores 绑定的逻辑核数量；0 表示不限核。
	CPUCores int `json:"cpu_cores"`
	// MemoryLimitBytes 内存硬限制；0 表示不限。
	MemoryLimitBytes int64 `json:"memory_limit_bytes"`
	// SwapLimitBytes swap 上限；0 表示不限。
	SwapLimitBytes int64 `json:"swap_limit_bytes"`
	// MemoryUsageBytes 当前内存使用量（cgroup memory.current）。
	MemoryUsageBytes int64 `json:"memory_usage_bytes"`
	// MemoryUsagePercent 当前内存使用率；未设限时为 0。
	MemoryUsagePercent float64 `json:"memory_usage_percent"`
	// CPUUsagePercent 两次采样之间的 CPU 使用率（100% = 一个逻辑核）。
	CPUUsagePercent float64 `json:"cpu_usage_percent"`
	// HostCPUs 宿主机逻辑核数量，供前端限制输入范围。
	HostCPUs int `json:"host_cpus"`
	// HostMemoryBytes 宿主机总内存，供前端展示与输入上限。
	HostMemoryBytes int64 `json:"host_memory_bytes"`
	// CgroupVersion 1 / 2；当前热更新以 cgroup2 为主。
	CgroupVersion int `json:"cgroup_version"`
	// Running 容器是否运行中；只有运行中才有实时使用量。
	Running bool `json:"running"`
}

// LXCResourceUpdate LXC 容器 CPU / 内存规格调整参数。
// 三个字段都使用 0 表示不限制；内存以字节传递，避免 MB 取整误差。
type LXCResourceUpdate struct {
	Name             string `json:"name"`
	CPUCores         int    `json:"cpu_cores"`
	MemoryLimitBytes int64  `json:"memory_limit_bytes"`
	SwapLimitBytes   int64  `json:"swap_limit_bytes"`
}
