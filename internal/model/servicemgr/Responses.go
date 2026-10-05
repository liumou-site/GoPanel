// Responses.go 系统服务管理域的读操作响应体（出参）。
package servicemgr

// Snapshot 服务管理总览（状态列表 + 环境信息）。
type Snapshot struct {
	Environment *Environment `json:"environment"` // 环境
	Services    []*Status    `json:"services"`    // 服务列表
}

// ActionResult 服务生命周期操作响应（POST /manager/services/:name/:action）。
type ActionResult struct {
	Name   string  `json:"name"`   // 服务标识
	Action string  `json:"action"` // 已执行的操作
	Status *Status `json:"status"` // 操作后的最新状态
}

// Environment 当前执行环境（供前端展示与引导）。
type Environment struct {
	Systemd bool   `json:"systemd"` // 是否检测到可用的 systemctl
	Hint    string `json:"hint"`    // 部署/权限提示
}

// Status 单个服务状态。
type Status struct {
	Name        string         `json:"name"`                // 服务标识（清单名）
	DisplayName string         `json:"display_name"`        // 展示名
	Description string         `json:"description"`         // 说明
	Unit        string         `json:"unit"`                // 实际使用的 systemd unit
	Installed   bool           `json:"installed"`           // 是否安装（unit/二进制/容器存在）
	Running     bool           `json:"running"`             // 是否运行中
	Enabled     bool           `json:"enabled"`             // 是否开机自启
	ActiveState string         `json:"active_state"`        // active / inactive / failed / unknown
	Version     string         `json:"version"`             // 版本号（探测失败为空）
	RunMode     string         `json:"run_mode"`            // native / docker
	Container   *ContainerInfo `json:"container,omitempty"` // 容器信息（容器运行时）
	Config      *ConfigInfo    `json:"config,omitempty"`    // 配置与站点数据
	// SelectedContainer 当前选中的容器 ID（容器模式；默认按 host 网络运行中优先）
	SelectedContainer string `json:"selected_container"`
	// Containers 该服务匹配到的全部容器候选（多实例时供前端手动选择，始终非 nil）
	Containers []ContainerCandidate `json:"containers"`
}

// ContainerCandidate 服务匹配到的容器候选（多实例选择用）。
type ContainerCandidate struct {
	ID          string `json:"id"`           // 容器 ID
	Name        string `json:"name"`         // 容器名
	Image       string `json:"image"`        // 镜像名
	State       string `json:"state"`        // running/exited 等
	Status      string `json:"status"`       // 人类可读状态描述
	HostNetwork bool   `json:"host_network"` // 是否 host 网络模式
}

// Fail2banJail 单个 jail 的封禁概览（fail2ban-client status <jail> 解析）。
type Fail2banJail struct {
	Name            string   `json:"name"`             // jail 名称
	CurrentlyBanned int      `json:"currently_banned"` // 当前封禁数
	TotalBanned     int      `json:"total_banned"`     // 累计封禁数
	BannedIPs       []string `json:"banned_ips"`       // 当前封禁的 IP 清单
	FileList        []string `json:"file_list"`        // 监控的日志文件
}

// Fail2banOverview Fail2ban 封禁概览（GET /manager/services/fail2ban/jails）。
type Fail2banOverview struct {
	TotalBanned int            `json:"total_banned"` // 当前封禁总数
	Jails       []Fail2banJail `json:"jails"`        // 各 jail 封禁详情
}

// InstallRequest 服务在线安装请求体（POST /manager/services/install）。
type InstallRequest struct {
	Name string `json:"name"` // 服务名（caddy / nginx / fail2ban）
}
