// Forward.go 端口转发规则（响应视图）。
//
// 旧实现的 PortForward 直接映射 nat 规则文本（ID 是 nft 句柄 / iptables
// 定位，List 靠解析规则集）。socat 方案下规则的真源是 DB（port_forward 表），
// 这里的 ID 就是规则 uuid，status 由「进程/unit 是否在跑」实时合成。
package firewall

// 端口转发运行状态（GET /firewall/forwards 的 status 字段）。
const (
	// ForwardRunning 运行中：socat 进程 / unit 处于活动状态，源端口正在被监听
	ForwardRunning = `running`
	// ForwardStopped 已停止：规则存档在册但未运行（用户停用，或恢复尚未执行）
	ForwardStopped = `stopped`
	// ForwardError 异常：启用中但启动失败（端口被占 / socat 缺失等），LastError 带原因
	ForwardError = `error`
)

// 源端口状态（GET /firewall/forwards 的 port_status 字段，由后台定时检测写入缓存）。
//
// 与 status 的区别：status 说明「规则的进程 / unit 还活着吗」，port_status 说明
// 「源端口此刻到底有没有被本规则监听」——socat 进程活着但端口被抢占、或者
// 进程反复崩溃重启，只有看端口状态才看得出来。
const (
	// SrcPortListening 本规则正在监听该源端口（转发链路就绪）
	SrcPortListening = `listening`
	// SrcPortIdle 端口空闲：规则未运行，也没有其他进程监听
	SrcPortIdle = `idle`
	// SrcPortConflict 端口被其他进程占用（规则监听不上，或已被抢占）
	SrcPortConflict = `conflict`
	// SrcPortUnbound 规则在运行但端口没有监听（socat 未真正绑定，属于异常）
	SrcPortUnbound = `unbound`
)

// PortForward 端口转发规则（响应视图）。
type PortForward struct {
	ID          string `json:"id"`           // 规则 uuid
	Protocol    string `json:"protocol"`     // 协议 tcp / udp
	SrcPort     string `json:"src_port"`     // 本机入口端口（socat 监听）
	DstIP       string `json:"dst_ip"`       // 目标地址（列表展示时回填 127.0.0.1）
	DstPort     string `json:"dst_port"`     // 目标端口
	InIface     string `json:"in_iface"`     // 入口网卡（空表示所有网卡）
	Remark      string `json:"remark"`       // 备注
	Local       bool   `json:"local"`        // 是否转发到本机（目标为空 / 回环）
	Status      string `json:"status"`       // 运行状态 running / stopped / error
	Enabled     bool   `json:"enabled"`      // 启停标记（停用后 status 恒为 stopped）
	PersistMode string `json:"persist_mode"` // 恢复方式 systemd / panel
	LastError   string `json:"last_error"`   // 最近一次失败原因（状态为 error 时必有）
	Raw         string `json:"raw"`          // 实际下发的 socat 命令行（排障用）
	PID         int    `json:"pid"`          // 兜底模式运行中的 pid（0 表示未运行）
	// PortStatus 源端口状态 listening / idle / conflict / unbound（空 = 尚未完成首次检测）
	PortStatus string `json:"port_status"`
	// PortOccupant 源端口占用者描述（conflict 时给出，如 socat(pid 1234) / nginx(pid 88)）
	PortOccupant string `json:"port_occupant"`
	// PortCheckedAt 最近一次源端口检测时间（Unix 秒，0 表示尚未检测）
	PortCheckedAt int64 `json:"port_checked_at"`
}
