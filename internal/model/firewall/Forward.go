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
}
