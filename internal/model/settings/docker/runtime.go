// Package docker 容器引擎设置相关的领域结构体。
//
// 设置持久化于框架 KV（key `system.docker_runtime`），决定面板发起的容器、
// 镜像、网络、卷请求落到哪个 Docker Engine API 兼容端点（Docker / Kiri）。
package docker

// 容器引擎类型与默认端点。
const (
	// KindDocker 原生 Docker 引擎。
	KindDocker = `docker`
	// KindKiri Kiri 引擎（Docker Engine API 兼容，Docker 专属daemon能力不可用）。
	KindKiri = `kiri`
	// DefaultDockerEndpoint Docker 默认 Unix socket。
	DefaultDockerEndpoint = `unix:///var/run/docker.sock`
	// DefaultKiriEndpoint Kiri 在 Linux 上的 Docker API socket。
	DefaultKiriEndpoint = `unix:///run/kiri/docker.sock`
)

// RuntimeSettings 容器引擎设置（保存于 KV `system.docker_runtime`）。
type RuntimeSettings struct {
	// Endpoint 引擎地址，形如 unix:///var/run/docker.sock 或 tcp://host:2375。
	Endpoint string `json:"endpoint"`
	// Kind 引擎类型：docker / kiri。
	Kind string `json:"kind"`
	// UpdatedAt 最近一次修改时间（Unix 秒，0=从未保存）。
	UpdatedAt int64 `json:"updated_at"`
}

// RuntimeProbe 引擎连通性探测结果（设置页「测试连接」与容器页状态标签共用）。
type RuntimeProbe struct {
	Endpoint string `json:"endpoint"`
	Kind     string `json:"kind"`
	// Reachable Engine API 是否可达（Ping 成功）。
	Reachable  bool   `json:"reachable"`
	Version    string `json:"version,omitempty"`
	APIVersion string `json:"api_version,omitempty"`
	// Message 不可达原因（可达时为空）。
	Message string `json:"message,omitempty"`
}

// SaveRuntimeRequest 保存容器引擎设置的请求体。
type SaveRuntimeRequest struct {
	// Endpoint 引擎地址；留空表示恢复默认 Docker 端点。
	Endpoint string `json:"endpoint"`
	// Kind 引擎类型；留空时按端点路径推断。
	Kind string `json:"kind,omitempty"`
}
