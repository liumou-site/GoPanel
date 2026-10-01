// model.go 防火墙域的领域结构体说明。
//
// 面板统一抽象 firewalld / ufw / iptables 等实现，规则以中立字段表达，
// 各实现通过 zone / permanent 等字段承载自身差异。
package firewall

// Rule 防火墙规则。
type Rule struct {
	ID        string `json:"id"`        // 规则标识（各实现原生编号/句柄）
	Backend   string `json:"backend"`   // 所属实现
	Zone      string `json:"zone"`      // 区域 / 表链（firewalld 为区域名，iptables 为「表/链」，如 filter/INPUT）
	Action    string `json:"action"`    // allow / deny / reject
	Direction string `json:"direction"` // in / out
	Protocol  string `json:"protocol"`  // tcp / udp / all(空)
	Port      string `json:"port"`      // 端口或端口范围，如 80 或 8000-8100
	Source    string `json:"source"`    // 来源地址 / CIDR
	Dest      string `json:"dest"`      // 目标地址 / CIDR（出站规则常用）
	Target    string `json:"target"`    // 原始目标（iptables 的 -j：ACCEPT / DROP / 自定义链 / MASQUERADE 等）
	Remark    string `json:"remark"`    // 备注（部分实现支持）
	Raw       string `json:"raw"`       // 原始规则文本，便于排障
	Permanent bool   `json:"permanent"` // 是否为永久规则（firewalld）
	// Status 生效状态 active（已生效）/ configured（已配置未生效）。
	// 规则可能只落在持久化配置里而未进入内核，或防火墙本身没启用。
	Status string `json:"status"`
	// StatusNote 生效状态说明（为什么算这个状态）
	StatusNote string `json:"status_note"`
}

// 规则生效状态取值（GET /firewall/rules 的 status 字段）。
const (
	// RuleActive 规则已在内核中生效，当前流量按此规则匹配
	RuleActive = `active`
	// RuleConfigured 规则已配置，但尚未生效（没进内核，或防火墙未启用）
	RuleConfigured = `configured`
)
