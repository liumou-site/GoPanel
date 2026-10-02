// Package firewall 操作系统防火墙管理。
//
// 设计目标（参考 1Panel 的防火墙模块）：
//   - 自动探测主机上实际启用的防火墙实现，支持主流方案：
//     firewalld（RHEL 系）、ufw（Debian 系）、nftables、iptables；
//   - 统一为「状态查询 + 规则增删改查 + 启停」的最小公共模型，
//     各实现差异在各自的 backend 中消化；
//   - 纯命令行下发（exec），不依赖 CGO，便于静态编译。
//   - 部署形态：仅支持二进制宿主机安装，命令直接在本机执行。
package firewall

// Backend 防火墙实现类型
type Backend string

const (
	// BackendFirewalld firewalld（RHEL / CentOS / Rocky / Alma / openEuler）
	BackendFirewalld Backend = `firewalld`
	// BackendUfw ufw（Ubuntu / Debian）
	BackendUfw Backend = `ufw`
	// BackendNftables nftables
	BackendNftables Backend = `nftables`
	// BackendIptables iptables / ip6tables
	BackendIptables Backend = `iptables`
	// BackendNone 未检测到可用防火墙
	BackendNone Backend = `none`
)

// Direction 规则方向
type Direction string

const (
	// DirectionIn 入站
	DirectionIn Direction = `in`
	// DirectionOut 出站
	DirectionOut Direction = `out`
)

// Action 规则动作
type Action string

const (
	// ActionAllow 放行
	ActionAllow Action = `allow`
	// ActionDeny 拒绝（丢包，无响应）
	ActionDeny Action = `deny`
	// ActionReject 拒绝（返回不可达）
	ActionReject Action = `reject`
)

// Protocol 协议
type Protocol string

const (
	// ProtocolTCP TCP
	ProtocolTCP Protocol = `tcp`
	// ProtocolUDP UDP
	ProtocolUDP Protocol = `udp`
)

// RuleQuery 规则查询条件
type RuleQuery struct {
	Direction string `json:"direction"` // 方向筛选 in/out
	Action    string `json:"action"`    // 动作筛选 allow/deny/reject
	Protocol  string `json:"protocol"`  // 协议筛选 tcp/udp
	Port      string `json:"port"`      // 端口筛选：单端口、列表、a-b / a:b 范围均可命中
	Source    string `json:"source"`    // 来源地址筛选（IP 或 CIDR 片段）
	Keyword   string `json:"keyword"`   // 关键字筛选（端口/IP/表链/备注/原始文本）
}

// CreateRuleOption 新增规则参数
type CreateRuleOption struct {
	Action    string `json:"action"`    // 动作 allow / deny / reject
	Direction string `json:"direction"` // 方向 in / out
	Protocol  string `json:"protocol"`  // 协议 tcp / udp
	Port      string `json:"port"`      // 端口（单端口或范围如 8000-9000）
	Source    string `json:"source"`    // 源 IP（CIDR）
	Dest      string `json:"dest"`      // 目标 IP（CIDR）
	Zone      string `json:"zone"`      // 区域/链（如 public）
	Permanent *bool  `json:"permanent"` // 是否持久化（nil = 未指定，按默认持久化处理）
	Remark    string `json:"remark"`    // 备注
}

// Persist 规则是否写入持久化配置。
//
// 用指针是为了区分「未传」与「显式传 false」：面板默认持久化（重启后仍在），
// 用户关掉开关时才传 false，此时规则只在当前运行期生效。
func (o *CreateRuleOption) Persist() bool {
	return o == nil || o.Permanent == nil || *o.Permanent
}
