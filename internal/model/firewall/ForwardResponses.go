// ForwardResponses.go 端口转发读操作响应体（出参）。
package firewall

// ForwardStatus 端口转发后端状态。
type ForwardStatus struct {
	Backend   string `json:"backend"`    // 当前转发后端 iptables / nftables
	Available bool   `json:"available"`  // 是否存在可用的转发后端
	Enabled   bool   `json:"enabled"`    // 转发规则结构是否已初始化并绑定
	IPForward bool   `json:"ip_forward"` // 内核 IPv4 转发是否已开启
	Supported bool   `json:"supported"`  // 当前后端是否支持端口转发
	Message   string `json:"message"`    // 状态说明 / 错误提示
}

// ForwardStatusResult 端口转发状态响应（GET /firewall/forwards/status）。
type ForwardStatusResult struct {
	Status *ForwardStatus `json:"status"` // 状态
}

// ForwardListResult 端口转发列表响应（GET /firewall/forwards）。
type ForwardListResult struct {
	List  []*PortForward `json:"list"`  // 列表
	Total int            `json:"total"` // 总计
}

// ForwardBackendListResult 转发后端列表响应（GET /firewall/forwards/backends）。
type ForwardBackendListResult struct {
	List []*ForwardBackendOption `json:"list"` // 列表
}

// ForwardBackendOption 转发后端选项。
type ForwardBackendOption struct {
	Value   string `json:"value"`   // 后端标识
	Label   string `json:"label"`   // 展示名称
	Present bool   `json:"present"` // 当前环境是否已安装
}
