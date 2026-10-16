// ForwardRequest.go 端口转发写操作请求体（入参）。
//
// 旧版 PortForwardOption 带 Backend（iptables/nftables）字段；socat 方案下
// 转发由 socat 进程承载，与内核 nat 后端解耦，该字段随之移除。
package firewall

// PortForwardOption 新增端口转发入参（POST /firewall/forwards）。
type PortForwardOption struct {
	Protocol string `json:"protocol"` // 协议 tcp / udp
	SrcPort  string `json:"src_port"` // 本机入口端口（socat 监听端口）
	DstIP    string `json:"dst_ip"`   // 目标地址，127.0.0.1 或空表示本机
	DstPort  string `json:"dst_port"` // 目标端口
	InIface  string `json:"in_iface"` // 入口网卡，可选（空=所有网卡）
	Remark   string `json:"remark"`   // 备注，可选
}

// ForwardDeleteInput 删除端口转发入参（DELETE /firewall/forwards）。
type ForwardDeleteInput struct {
	Uuid string `json:"id"` // 规则 uuid
}

// ForwardOperateInput 启停端口转发入参（POST /firewall/forwards/operate）。
type ForwardOperateInput struct {
	Uuid   string `json:"id"`     // 规则 uuid
	Action string `json:"action"` // start 启动 / stop 停止
}
