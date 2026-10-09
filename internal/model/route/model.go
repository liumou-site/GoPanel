// model.go 系统路由管理域的领域结构体。
//
// 面板把宿主机的内核路由表（IPv4 / IPv6）搬进界面：默认网关、网卡直连路由、
// 静态路由与策略路由都可视化，静态路由支持面板内增删。
//
// 与「端口转发」（NAT 改包）的区别：路由决定包往哪个网卡/下一跳走，
// 是选路问题，不是地址改写问题 —— 两者互补，实施层次不同。
package route

// Scope 路由作用域：内核对一条路由适用范围的标注。
const (
	// ScopeUniverse 全局路由（可跨网卡，默认网关即此作用域）
	ScopeUniverse = `universe`
	// ScopeLink 直连路由（目标网段的下一条就是本机网卡上的对端）
	ScopeLink = `link`
	// ScopeHost 主机路由（仅本机）
	ScopeHost = `host`
)

// Table 路由表标识（iproute2 内置表 + 自定义表名/编号）。
const (
	// TableMain 主路由表（默认，绝大多数路由在此）
	TableMain = `main`
	// TableLocal 本地表（内核自动维护的本机地址路由，面板只读）
	TableLocal = `local`
)

// sysctl 可持久化文件（与端口转发同源，进程重启后策略路由仍生效）
const (
	sysctlDir     = `/etc/sysctl.d`
	sysctlFile    = `98-gopanel-sysctl.conf`
	sysctlRPFKey  = `net.ipv4.conf.all.rp_filter`
	sysctlRPFNote = `# 由 GoPanel 路由管理写入（反向路径过滤，严格模式 1 / 宽松模式 2）`
)

// Rule 一条路由（内核路由表条目）。
type Rule struct {
	ID          string `json:"id"`          // 稳定标识：family|table|目标|网关|网卡 计算所得，供前端定位
	Family      string `json:"family"`      // 地址族 ipv4 / ipv6
	Table       string `json:"table"`       // 路由表 main / local / 自定义表名或编号
	Destination string `json:"destination"` // 目标网段或主机地址，default 表示默认路由
	Gateway     string `json:"gateway"`     // 下一跳网关（直连路由为空）
	Device      string `json:"device"`      // 出口网卡
	Source      string `json:"source"`      // 源地址提示（src 选项，常为空）
	Metric      int    `json:"metric"`      // 度量值（同目标多条路由的优先级）
	Scope       string `json:"scope"`       // 作用域 universe / link / host
	Type        string `json:"type"`        // 路由类型，如 unicast / local / broadcast / blackhole
	Protocol    string `json:"protocol"`    // 路由来源协议，如 kernel / static / boot
	Managed     bool   `json:"managed"`     // 是否为面板可管理的静态路由（内核/local 表之外）
	Raw         string `json:"raw"`         // 原始行文本，便于排障
}

// Device 网卡（供表单选择出口网卡）。
type Device struct {
	Name    string   `json:"name"`    // 网卡名，如 eth0
	Up      bool     `json:"up"`      // 是否 UP
	Address []string `json:"address"` // 已配置的 IPv4 / IPv6 地址（含前缀）
	Default bool     `json:"default"` // 是否为默认出口（默认路由所在网卡）
}

// PolicyRule 策略路由规则（ip rule）：按源地址 / 目标地址 / 防火墙标记等条件查不同的表。
type PolicyRule struct {
	ID       string `json:"id"`       // 稳定标识：优先级 + 条件计算所得
	Priority int    `json:"priority"` // 优先级（值越小越先生效）
	Family   string `json:"family"`   // 地址族 ipv4 / ipv6
	From     string `json:"from"`     // 源地址条件（all 表示不限）
	To       string `json:"to"`       // 目标地址条件（all 表示不限）
	FwMark   string `json:"fwmark"`   // 防火墙标记条件
	Table    string `json:"table"`    // 命中后查的表
	Action   string `json:"action"`   // 动作 lookup / blackhole / unreachable 等
	Suppress bool   `json:"suppress"` // 是否为内核自动生成（前缀抑制规则，不可删）
	Raw      string `json:"raw"`      // 原始行文本
}

// Permission 路由读写的权限结论（权限不足时不下发任何写命令）。
type Permission struct {
	CanRead  bool   `json:"can_read"`  // 能否读取路由表
	CanWrite bool   `json:"can_write"` // 能否修改路由表
	IsRoot   bool   `json:"is_root"`   // 是否以 root 运行
	Euid     int    `json:"euid"`      // 有效用户 ID
	Reason   string `json:"reason"`    // 结论说明
	Hint     string `json:"hint"`      // 如何补齐权限
}

// Status 路由管理环境状态（GET /route/status）。
type Status struct {
	Supported  bool        `json:"supported"`  // 当前环境是否支持（有 iproute2）
	Available  bool        `json:"available"`  // iproute2 是否可用
	IPForward  bool        `json:"ip_forward"` // 内核 IPv4 转发是否开启
	RPFilter   string      `json:"rp_filter"`  // 反向路径过滤模式 strict/loose/off
	Permission *Permission `json:"permission"` // 读写权限结论
	Devices    []*Device   `json:"devices"`    // 网卡清单
	Message    string      `json:"message"`    // 状态说明
}

// ListResult 路由表查询结果（GET /route/list）。
type ListResult struct {
	List  []*Rule `json:"list"`  // 路由条目
	Total int     `json:"total"` // 总数
}

// PolicyListResult 策略路由查询结果（GET /route/policies）。
type PolicyListResult struct {
	List  []*PolicyRule `json:"list"`  // 策略路由条目
	Total int           `json:"total"` // 总数
}

// DeviceListResult 网卡清单（GET /route/devices）。
type DeviceListResult struct {
	List []*Device `json:"list"` // 网卡
}

// CreateRequest 新增静态路由请求体（POST /route/rules）。
type CreateRequest struct {
	Family      string `json:"family"`      // 地址族 ipv4 / ipv6，默认 ipv4
	Table       string `json:"table"`       // 目标表，默认 main
	Destination string `json:"destination"` // 目标网段或主机地址（必填）
	Gateway     string `json:"gateway"`     // 下一跳网关（与网卡至少一项）
	Device      string `json:"device"`      // 出口网卡（与网关至少一项）
	Metric      int    `json:"metric"`      // 度量值，0 = 不设置
	OnLink      bool   `json:"on_link"`     // 网关必须直连（目标网段与网关不同网段时用）
	Persist     bool   `json:"persist"`     // 是否写入系统配置持久化（重启后保留）
	Remark      string `json:"remark"`      // 备注（不落库，仅用于日志）
}

// DeleteRequest 删除静态路由请求体（DELETE /route/rules）。
type DeleteRequest struct {
	Family      string `json:"family"`      // 地址族
	Table       string `json:"table"`       // 目标表
	Destination string `json:"destination"` // 目标网段
	Gateway     string `json:"gateway"`     // 下一跳（同目标多条路由时用于精确定位）
	Device      string `json:"device"`      // 出口网卡（同上）
	Persist     bool   `json:"persist"`     // 是否顺带从系统配置中移除
}

// PolicyCreateRequest 新增策略路由请求体（POST /route/policies）。
type PolicyCreateRequest struct {
	Family   string `json:"family"`   // 地址族
	Priority int    `json:"priority"` // 优先级（1~32765，0 = 自动取一个空档）
	From     string `json:"from"`     // 源地址条件（CIDR 或 IP，留空表示不限）
	To       string `json:"to"`       // 目标地址条件（留空表示不限）
	FwMark   string `json:"fwmark"`   // 防火墙标记条件（可选）
	Table    string `json:"table"`    // 命中后查的表（默认 main）
	Persist  bool   `json:"persist"`  // 是否持久化
}

// PolicyDeleteRequest 删除策略路由请求体（DELETE /route/policies）。
type PolicyDeleteRequest struct {
	Family   string `json:"family"`   // 地址族
	Priority int    `json:"priority"` // 优先级
	From     string `json:"from"`     // 源地址条件
	To       string `json:"to"`       // 目标地址条件
	FwMark   string `json:"fwmark"`   // 防火墙标记条件
	Table    string `json:"table"`    // 查的表
	Persist  bool   `json:"persist"`  // 是否顺带从系统配置中移除
}
