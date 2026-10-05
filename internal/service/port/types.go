// Package port 主机端口监听信息采集。
//
// 设计目标（参考 1Panel 的端口监控）：
//   - 展示主机上处于监听状态的端口及其关联信息：
//     端口号、协议（tcp/udp）、监听地址、进程号、进程路径、进程名；
//   - 支持按协议筛选（tcp / udp），并可与防火墙规则联动，
//     标注每个端口在防火墙中是否已放行；
//   - 实现方式：纯标准库解析 /proc/net/{tcp,tcp6,udp,udp6}，
//     再通过 socket inode 关联 /proc/<pid>/fd 得到所属进程，
//     不依赖 ss / netstat / lsof，静态编译即可跨发行版使用；
//   - 部署形态：二进制宿主机安装，直接采集本机 /proc 数据。
package port

// Protocol 网络协议
type Protocol string

const (
	// ProtocolTCP TCP
	ProtocolTCP Protocol = `tcp`
	// ProtocolUDP UDP
	ProtocolUDP Protocol = `udp`
)

// ListeningPort 监听端口信息
type ListeningPort struct {
	Port       int    `json:"port"`        // 端口号
	Protocol   string `json:"protocol"`    // 协议：tcp / udp
	Family     string `json:"family"`      // 地址族：ipv4 / ipv6
	Address    string `json:"address"`     // 监听地址（0.0.0.0 表示全部网卡）
	Expose     bool   `json:"expose"`      // 是否对外暴露（监听 0.0.0.0 / ::）
	PID        int    `json:"pid"`         // 进程号（无法关联时为 0）
	Process    string `json:"process"`     // 进程名
	Path       string `json:"path"`        // 进程可执行文件路径
	Cmdline    string `json:"cmdline"`     // 进程启动命令行
	User       string `json:"user"`        // 进程所属用户
	Firewall   string `json:"firewall"`    // 防火墙放行状态：allowed / denied / unknown / disabled / none
	FirewallOK bool   `json:"firewall_ok"` // 是否已放行（未知或关闭时为 false）
	FirewallID string `json:"firewall_id"` // 命中的防火墙实现（firewalld / ufw / nftables / iptables）
	RuleID     string `json:"rule_id"`     // 命中的规则标识（便于排障）
}

// Query 端口查询条件（多条件 AND 组合，字段留空表示不限制）
type Query struct {
	Protocol string `json:"protocol"` // 协议筛选：tcp / udp / 空=全部
	Keyword  string `json:"keyword"`  // 关键字筛选：端口 / 地址 / 进程名 / 路径 / 用户
	Expose   string `json:"expose"`   // 暴露筛选：exposed=对外暴露 / local=仅本机 / 空=全部
	Firewall string `json:"firewall"` // 防火墙筛选：ok=已放行 / unprotected=未放行 / allowed / denied / unknown / disabled / none / 空=全部
	User     string `json:"user"`     // 用户筛选：进程所属用户精确匹配（如 root）；unowned=未关联进程 / 空=全部
}

// Summary 汇总信息
type Summary struct {
	Total     int            `json:"total"`     // 监听端口总数
	TCP       int            `json:"tcp"`       // TCP 数量
	UDP       int            `json:"udp"`       // UDP 数量
	Expose    int            `json:"expose"`    // 对外暴露数量
	Unowned   int            `json:"unowned"`   // 未关联到进程的数量
	Protected int            `json:"protected"` // 防火墙已放行数量
	Uncovered int            `json:"uncovered"` // 对外暴露但未放行数量（有风险）
	Protocols map[string]int `json:"protocols"` // 各协议数量（供筛选项）
}
