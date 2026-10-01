// Forward.go 端口转发领域实体。
//
// 参考 1Panel「主机 - 防火墙 - 端口转发」：把本机某端口的流量，
// 转发到本机另一端口（local，REDIRECT/redirect）或其他服务器的
// 目标端口（DNAT + MASQUERADE）。端口转发仅由 iptables / nftables
// 承载，独立于系统防火墙后端（firewalld / ufw 不支持）。
package firewall

// PortForward 端口转发规则。
type PortForward struct {
	ID       string `json:"id"`       // 规则标识（nftables 句柄 / iptables 规则定位）
	Backend  string `json:"backend"`  // 转发后端 iptables / nftables
	Protocol string `json:"protocol"` // 协议 tcp / udp
	SrcPort  string `json:"src_port"` // 本机入口端口（被转发的端口）
	DstIP    string `json:"dst_ip"`   // 目标地址，127.0.0.1 表示本机
	DstPort  string `json:"dst_port"` // 目标端口
	InIface  string `json:"in_iface"` // 入口网卡（空表示所有网卡）
	Remark   string `json:"remark"`   // 备注
	Local    bool   `json:"local"`    // 是否转发到本机（REDIRECT / redirect）
	Status   string `json:"status"`   // 生效状态 active / missing
	Raw      string `json:"raw"`      // 原始规则文本，便于排障
}

// 转发规则生效状态。
const (
	// ForwardActive 规则已在运行时生效
	ForwardActive = `active`
	// ForwardMissing 规则仅持久化、运行时缺失（需重新绑定/生效）
	ForwardMissing = `missing`
)
