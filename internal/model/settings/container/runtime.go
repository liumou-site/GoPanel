// Package container 容器引擎设置相关的领域结构体。
//
// 设置持久化于框架 KV（key `system.docker_runtime`），决定面板发起的容器、
// 镜像、网络、卷请求落到哪个 Docker Engine API 兼容端点（Docker / Kiri / Podman）。
package container

// 容器引擎类型与默认端点。
const (
	// KindDocker 原生 Docker 引擎。
	KindDocker = `docker`
	// KindKiri Kiri 引擎（Docker Engine API 兼容，Docker 专属daemon能力不可用）。
	KindKiri = `kiri`
	// KindPodman Podman 引擎（Docker Engine API 兼容，无 daemon，Docker 专属能力不可用）。
	KindPodman = `podman`
	// KindNerdctl nerdctl 引擎（标准 nerdctl 为 containerd CLI，不是 Docker API；
	// 面板通过内置 Docker API → nerdctl CLI 适配桥接入，Docker 专属 daemon 能力不可用）。
	KindNerdctl = `nerdctl`
	// KindLXC LXC 系统容器引擎（标准 lxc-* CLI，无 Docker API；
	// 面板通过内置适配桥接入容器生命周期，镜像/网络/卷/编排没有 Docker 等价语义）。
	KindLXC = `lxc`
	// DefaultDockerEndpoint Docker 默认 Unix socket。
	DefaultDockerEndpoint = `unix:///var/run/docker.sock`
	// DefaultKiriEndpoint Kiri 在 Linux 上的 Docker API socket。
	DefaultKiriEndpoint = `unix:///run/kiri/docker.sock`
	// DefaultPodmanEndpoint Podman 的 Docker API 兼容 socket。
	DefaultPodmanEndpoint = `unix:///run/podman/podman.sock`
	// DefaultNerdctlEndpoint GoPanel 内置 nerdctl 适配桥的本地 socket。
	// 标准 nerdctl 只提供 CLI，不提供 Docker Engine API；该 socket 由面板进程启动。
	DefaultNerdctlEndpoint = `unix:///run/gopanel/nerdctl.sock`
	// DefaultLXCEndpoint GoPanel 内置 LXC 适配桥的本地 socket。
	// LXC 只提供 lxc-* CLI，不提供 Docker Engine API；该 socket 由面板进程启动。
	DefaultLXCEndpoint = `unix:///run/gopanel/lxc.sock`
)

// RuntimeSettings 容器引擎设置（保存于 KV `system.docker_runtime`）。
type RuntimeSettings struct {
	// Endpoint 引擎地址，形如 unix:///var/run/docker.sock 或 tcp://host:2375。
	Endpoint string `json:"endpoint"`
	// Kind 引擎类型：docker / kiri / podman。
	Kind string `json:"kind"`
	// UpdatedAt 最近一次修改时间（Unix 秒，0=从未保存）。
	UpdatedAt int64 `json:"updated_at"`
	// UserSelected 用户是否已显式选择默认引擎（存在 KV 记录即为 true）。
	// 多引擎并存且未显式选择时，接口要求用户先选择，不静默默认 Docker。
	UserSelected bool `json:"user_selected"`
	// VisibleEngines 列表页默认展示的引擎类型；为空表示展示全部（默认）。
	// 只影响容器 / 镜像聚合列表的默认范围，不影响默认执行引擎与单引擎操作。
	VisibleEngines []string `json:"visible_engines,omitempty"`
}

// EngineCandidate 探测到的一个本机容器引擎（多引擎选择列表项）。
type EngineCandidate struct {
	// Kind 引擎类型：docker / kiri / podman。
	Kind string `json:"kind"`
	// Label 引擎展示名（同一类型有多个端点时带所属用户，如 Podman（testuser））。
	Label string `json:"label"`
	// Endpoint 默认端点。
	Endpoint string `json:"endpoint"`
	// Owner 端点所属的宿主用户（按 socket 文件属主解析；tcp 端点或解析失败为空）。
	Owner string `json:"owner,omitempty"`
	// Exists 端点 socket / 地址是否存在（tcp 端点不做存在性检查，恒为 true）。
	Exists bool `json:"exists"`
	// Accessible 当前面板用户能否连上该端点（unix socket 试连；tcp 视为可连）。
	Accessible bool `json:"accessible"`
	// RestrictedReason 非空表示端点可连、但不能用来跑容器（如 Linux 用户态 Kiri
	// 需要 root 守护进程）；该端点不参与默认引擎选择与容器聚合。
	RestrictedReason string `json:"restricted_reason,omitempty"`
}

// RuntimeProbe 引擎连通性探测结果（设置页「测试连接」与容器页状态标签共用）。
type RuntimeProbe struct {
	Endpoint string `json:"endpoint"`
	Kind     string `json:"kind"`
	// Owner 端点所属宿主用户（unix socket 属主；tcp 端点为空）。
	Owner string `json:"owner,omitempty"`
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
	// TLS 探测远程端点时使用的 TLS 配置（仅 Probe 使用，保存设置不接受）。
	TLS *RemoteEngineTLS `json:"tls,omitempty"`
	// VisibleEngines 列表页默认展示的引擎类型；空数组（或不提交）表示全部。
	// 每次保存都以本次提交为准：不区分「未提交」与「提交空值」。
	VisibleEngines []string `json:"visible_engines,omitempty"`
}
