// ForwardRequest.go 端口转发写操作请求体（入参）。
package firewall

// PortForwardOption 新增端口转发入参（POST /firewall/forwards）。
type PortForwardOption struct {
	Backend  string `json:"backend"`  // 转发后端 iptables / nftables，空=自动探测
	Protocol string `json:"protocol"` // 协议 tcp / udp
	SrcPort  string `json:"src_port"` // 本机入口端口
	DstIP    string `json:"dst_ip"`   // 目标地址，127.0.0.1 或空表示本机
	DstPort  string `json:"dst_port"` // 目标端口
	InIface  string `json:"in_iface"` // 入口网卡，可选
	Remark   string `json:"remark"`   // 备注，可选
}
