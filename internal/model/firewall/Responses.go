// Responses.go 防火墙域的读操作响应体（出参）。
package firewall

// StatusResult 防火墙状态响应（GET /firewall/status）。
type StatusResult struct {
	Status      *Status      `json:"status"`      // 状态
	Environment *Environment `json:"environment"` // 环境
	Permission  *Permission  `json:"permission"`  // 权限检测结果
}

// RuleListResult 防火墙规则列表响应（GET /firewall/rules）。
type RuleListResult struct {
	List  []*Rule `json:"list"`  // 列表
	Total int     `json:"total"` // 总计
}

// BackendListResult 防火墙实现列表响应（GET /firewall/backends）。
type BackendListResult struct {
	List []*BackendOption `json:"list"` // 列表
}

// PortStatus 端口模块展示用的防火墙状态（仅需展示关心的字段）。
type PortStatus struct {
	Backend   string `json:"backend"`   // 当前使用的防火墙实现
	Available bool   `json:"available"` // 是否存在可用实现
	Enabled   bool   `json:"enabled"`   // 是否处于开启状态
	Supported bool   `json:"supported"` // 当前实现是否支持规则管理
	Message   string `json:"message"`   // 附加说明（如不支持的原因）
}

// ToPortStatus 转换为端口模块展示用的状态。
func (s *Status) ToPortStatus() *PortStatus {
	if s == nil {
		return nil
	}
	return &PortStatus{
		Backend:   s.Backend,
		Available: s.Available,
		Enabled:   s.Enabled,
		Supported: s.Supported,
		Message:   s.Message,
	}
}

// Status 防火墙状态。
type Status struct {
	Backend   string `json:"backend"`   // 当前使用的防火墙实现
	Available bool   `json:"available"` // 是否存在可用实现
	Enabled   bool   `json:"enabled"`   // 是否处于开启状态
	Running   bool   `json:"running"`   // 服务是否在运行（部分实现与 enabled 等价）
	Version   string `json:"version"`   // 版本信息
	Detected  string `json:"detected"`  // 探测到的全部实现，逗号分隔
	Supported bool   `json:"supported"` // 当前实现是否支持规则管理
	Message   string `json:"message"`   // 附加说明（如不支持的原因）
}

// Permission 防火墙命令的权限检测结果（ISSUE #228）。
//
// 权限不足时不执行任何改配置的命令，页面据本结构说明「缺什么」。
type Permission struct {
	CanRead     bool   `json:"can_read"`      // 能否读取防火墙规则
	CanWrite    bool   `json:"can_write"`     // 能否修改防火墙规则
	IsRoot      bool   `json:"is_root"`       // 是否为 root（euid 0）
	Euid        int    `json:"euid"`          // 当前有效用户 ID
	CapNetAdmin bool   `json:"cap_net_admin"` // 是否具备 CAP_NET_ADMIN
	CapSysAdmin bool   `json:"cap_sys_admin"` // 是否具备 CAP_SYS_ADMIN
	Reason      string `json:"reason"`        // 结论说明（权限充足 / 缺什么）
	Hint        string `json:"hint"`          // 如何补齐权限
}

// Environment 防火墙执行环境（容器/宿主机差异提示）。
type Environment struct {
	HostRoot    string `json:"host_root"`    // 宿主机根目录挂载点（空=直接管理本机）
	InContainer bool   `json:"in_container"` // 是否在容器内
	HostKernel  bool   `json:"host_kernel"`  // 是否已直接处于宿主机内核命名空间（共享 pid+net）
	ManageHost  bool   `json:"manage_host"`  // 命令是否作用于宿主机（宿主机直连或已挂载宿主机）
	Hostname    string `json:"hostname"`     // 当前主机名
	Hint        string `json:"hint"`         // 部署提示（仅在需要额外配置时给出）
}

// BackendOption 防火墙实现选项（下拉展示）。
type BackendOption struct {
	Value string `json:"value"` // 实现标识
	Label string `json:"label"` // 展示名称
	OS    string `json:"os"`    // 典型适用系统
}
