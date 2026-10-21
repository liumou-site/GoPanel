// ForwardResponses.go 端口转发读操作响应体（出参）。
package firewall

// ForwardStatus 端口转发引擎状态。
type ForwardStatus struct {
	Engine         string `json:"engine"`          // 转发引擎（固定 socat）
	Available      bool   `json:"available"`       // socat 是否可用（已安装且能执行）
	SystemdPresent bool   `json:"systemd_present"` // 是否具备 systemd（决定默认恢复方式）
	PersistMode    string `json:"persist_mode"`    // 当前主恢复方式 systemd / panel
	Supported      bool   `json:"supported"`       // 是否支持端口转发（socat 可用即为真）
	Message        string `json:"message"`         // 状态说明 / 错误提示
}

// ForwardStatusResult 端口转发状态响应（GET /firewall/forwards/status）。
type ForwardStatusResult struct {
	Status *ForwardStatus `json:"status"` // 状态
}

// ForwardListResult 端口转发列表响应（GET /firewall/forwards）。
type ForwardListResult struct {
	List  []*PortForward `json:"list"`  // 当前页规则列表
	Total int            `json:"total"` // 分页前总数
	Page  int            `json:"page"`  // 当前页码（size<0 时为 1）
	Size  int            `json:"size"`  // 每页条数（-1 表示不分页）
}
