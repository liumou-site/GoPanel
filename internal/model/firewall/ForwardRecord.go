// ForwardRecord.go 端口转发规则的持久化存档（表 port_forward）。
//
// 与旧方案的本质区别：旧实现把「规则在哪」交给内核 nat 表，列表靠实时
// 解析规则集反推，删一条规则要拿原始规则文本去比对——源端口一旦被 nat
// 改写（PREROUTING/OUTPUT 双跳转）连本机自己也访问不了，用户侧表现就是
// 「配了转发，两个端口一起废」。
//
// socat 方案改为 **DB 存档驱动**：规则的真源是这张表，运行时只是它的投影
// （一条规则 = 一个 socat 进程或一个 systemd unit）。因此删除按 uuid 精确
// 删除，不再依赖任何外部规则集的文本形态。
package firewall

// 持久化 / 恢复方式。
const (
	// PersistSystemd 由 systemd unit 承载（机器重启自动恢复）
	PersistSystemd = `systemd`
	// PersistPanel 由面板托管（面板重启时重拉，机器重启后面板没自启则丢失）
	PersistPanel = `panel`
)

// PortForwardRecord 端口转发规则存档（表 port_forward）。
type PortForwardRecord struct {
	Id   uint   `gorm:"primaryKey;column:id" json:"-" xml:"-"`              // 主键ID
	Uuid string `gorm:"column:uuid;size:36;uniqueIndex" json:"id" xml:"id"` // 全局标识（UUIDv7，Create 时自动填充）
	// 规则五要素
	Protocol string `gorm:"column:protocol;size:8" json:"protocol" xml:"protocol"`  // 协议 tcp / udp
	SrcPort  string `gorm:"column:src_port;size:16" json:"src_port" xml:"src_port"` // 本机入口端口（socat 监听端口）
	DstIP    string `gorm:"column:dst_ip;size:64" json:"dst_ip" xml:"dst_ip"`       // 目标地址，空 / 127.0.0.1 表示本机
	DstPort  string `gorm:"column:dst_port;size:16" json:"dst_port" xml:"dst_port"` // 目标端口
	InIface  string `gorm:"column:in_iface;size:32" json:"in_iface" xml:"in_iface"` // 入口网卡，空=全部
	Remark   string `gorm:"column:remark;size:255" json:"remark" xml:"remark"`      // 备注
	// 运行态与恢复方式
	Enabled     bool   `gorm:"column:enabled" json:"enabled" xml:"enabled"`                        // 启停状态（停用不占用源端口）
	PersistMode string `gorm:"column:persist_mode;size:16" json:"persist_mode" xml:"persist_mode"` // 恢复方式 systemd / panel
	UnitName    string `gorm:"column:unit_name;size:128" json:"unit_name" xml:"unit_name"`         // systemd 模式的 unit 名（兜底模式为空）
	PID         int    `gorm:"column:pid" json:"pid" xml:"pid"`                                    // 兜底模式最后已知 pid（展示用，不据此强决策）
	LastError   string `gorm:"column:last_error;size:512" json:"last_error" xml:"last_error"`      // 最近一次失败原因（空=正常）
	Created     uint   `gorm:"column:created" json:"created" xml:"created"`                        // 创建时间（Unix 秒）
	Updated     uint   `gorm:"column:updated" json:"updated" xml:"updated"`                        // 更新时间（Unix 秒）
}

// TableName 表名
func (PortForwardRecord) TableName() string { return `port_forward` }
