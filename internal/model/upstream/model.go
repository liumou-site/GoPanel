// model.go 上游域的落库实体与领域方法。
//
// 后端节点是全局基础资源：节点独立于上游存在（upstream_node），
// 上游经绑定关系（upstream_node_bind）引用节点，权重与备用节点在
// 绑定上配置——同一节点可被多个上游以不同权重复用；而代理↔上游
// （proxy_upstream_bind）约束为单绑定：一个网站至多绑定一个上游组。
// 因此「上游 → dial 列表」只有一种表达方式：绑定 → 节点资源 → Dial()。
package upstream

import (
	"net"
	"strconv"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/model/enum"
)

// Upstream 上游资产（负载均衡组）。
//
// 上游只是后端节点的组合概念，不承载 HTTP/HTTPS 等节点协议；
// 后端节点是全局基础资源：组上不再保存任何节点明细（地址/端口/权重），
// 转发目标完全由绑定关系决定；Weight 仅为新建绑定的默认权重。
type Upstream struct {
	Id          uint             `gorm:"primaryKey;column:id" json:"id" xml:"id"`                                                // 主键ID
	Uuid        string           `gorm:"column:uuid;size:36;uniqueIndex" json:"uuid" xml:"uuid"`                                 // 全局标识（UUIDv7）
	Name        string           `gorm:"column:name;size:100" json:"name" xml:"name"`                                            // 上游组名称
	LoadBalance enum.LoadBalance `gorm:"column:load_balance;size:20;default:round_robin" json:"load_balance" xml:"load_balance"` // 负载均衡策略（轮询 / IP哈希 / 最少连接 / 随机）
	Weight      int              `gorm:"column:weight" json:"weight" xml:"weight"`                                               // 默认权重（新建绑定的初始权重）
	MaxFails    int              `gorm:"column:max_fails" json:"max_fails" xml:"max_fails"`                                      // 最大失败次数
	FailTimeout int              `gorm:"column:fail_timeout" json:"fail_timeout" xml:"fail_timeout"`                             // 失败超时时间（秒）
	HealthCheck enum.Switch      `gorm:"column:health_check;size:5" json:"health_check" xml:"health_check"`                      // 是否启用健康检查
	HealthPath  string           `gorm:"column:health_path;size:200" json:"health_path" xml:"health_path"`                       // 健康检查路径
	Status      enum.Status      `gorm:"column:status;size:10" json:"status" xml:"status"`                                       // 状态
	Online      enum.Online      `gorm:"column:online;size:5" json:"online" xml:"online"`                                        // 整体在线状态
	LastCheckAt uint             `gorm:"column:last_check_at" json:"last_check_at" xml:"last_check_at"`                          // 最近健康检查时间（Unix 秒）
	Remark      string           `gorm:"column:remark;size:255" json:"remark" xml:"remark"`                                      // 备注
	Created     uint             `gorm:"column:created" json:"created" xml:"created"`                                            // 创建时间（Unix 秒）
	Updated     uint             `gorm:"column:updated" json:"updated" xml:"updated"`                                            // 更新时间（Unix 秒）
	AppIdent    string           `gorm:"column:app_ident;size:120;index" json:"app_ident" xml:"app_ident"`                       // 来源应用标识（商店应用端口自动创建时写入；空=手工创建）
}

// TableName 表名
func (Upstream) TableName() string { return `upstream` }

// ApplyDefaults 新建时的业务默认值规范化
func (m *Upstream) ApplyDefaults() {
	m.LoadBalance = m.LoadBalance.Normalize()
	if !m.LoadBalance.Valid() {
		m.LoadBalance = enum.LoadBalanceRoundRobin
	}
	if m.Weight == 0 {
		m.Weight = 1
	}
	if m.MaxFails == 0 {
		m.MaxFails = 3
	}
	if m.FailTimeout == 0 {
		m.FailTimeout = 10
	}
	if len(m.HealthCheck) == 0 {
		m.HealthCheck = enum.Off
	}
	if len(m.HealthPath) == 0 {
		m.HealthPath = `/`
	}
	if len(m.Status) == 0 {
		m.Status = enum.Enabled
	}
	if len(m.Online) == 0 {
		m.Online = enum.OnlineOff
	}
}

// NodeProtocol 后端节点协议。
//
// 协议属于后端节点自身：HTTP/HTTPS 决定健康探测发起的 scheme，
// TCP/GRPC 仅做 TCP 拨测。上游组不保存协议，只组合节点。
type NodeProtocol string

// 后端节点协议取值
const (
	// NodeProtocolHTTP 明文 HTTP 后端
	NodeProtocolHTTP NodeProtocol = `http`
	// NodeProtocolHTTPS TLS HTTP 后端
	NodeProtocolHTTPS NodeProtocol = `https`
	// NodeProtocolTCP 纯 TCP 后端
	NodeProtocolTCP NodeProtocol = `tcp`
	// NodeProtocolGRPC gRPC 后端（按 TCP 拨测）
	NodeProtocolGRPC NodeProtocol = `grpc`
)

// Normalize 协议归一化：去空白转小写，空值取 http。
func (p NodeProtocol) Normalize() NodeProtocol {
	p = NodeProtocol(strings.ToLower(strings.TrimSpace(string(p))))
	if len(p) == 0 {
		return NodeProtocolHTTP
	}
	return p
}

// Valid 是否为受支持的节点协议。
func (p NodeProtocol) Valid() bool {
	switch p {
	case NodeProtocolHTTP, NodeProtocolHTTPS, NodeProtocolTCP, NodeProtocolGRPC:
		return true
	}
	return false
}

// IsHTTP 是否为 HTTP 系协议（健康探测可按路径发 HTTP 请求）。
func (p NodeProtocol) IsHTTP() bool {
	p = p.Normalize()
	return p == NodeProtocolHTTP || p == NodeProtocolHTTPS
}

// Node 后端节点（全局基础资源）。
//
// 节点独立于上游存在，描述协议、转发目标（地址 + 端口）与探活状态；
// 权重与备用节点不在节点上配置（由上游的绑定关系决定），失败参数
// 沿用所属上游组配置。同一节点可被多个上游绑定复用。
type Node struct {
	Id          uint         `gorm:"primaryKey;column:id" json:"id" xml:"id"`                             // 主键ID
	Uuid        string       `gorm:"column:uuid;size:36;uniqueIndex" json:"uuid" xml:"uuid"`              // 全局标识（UUIDv7）
	Name        string       `gorm:"column:name;size:100" json:"name" xml:"name"`                         // 节点名称（唯一）
	Protocol    NodeProtocol `gorm:"column:protocol;size:10;default:http" json:"protocol" xml:"protocol"` // 节点协议（http/https/tcp/grpc）
	Address     string       `gorm:"column:address;size:100" json:"address" xml:"address"`                // 节点地址（IP 或域名，支持 unix:/变量形式）
	Port        int          `gorm:"column:port" json:"port" xml:"port"`                                  // 节点端口
	Remark      string       `gorm:"column:remark;size:255" json:"remark" xml:"remark"`                   // 备注
	AppIdent    string       `gorm:"column:app_ident;size:120;index" json:"app_ident" xml:"app_ident"`    // 来源应用标识（商店应用端口自动创建时写入；空=手工创建）
	Status      enum.Status  `gorm:"column:status;size:10" json:"status" xml:"status"`                    // 状态（禁用后所有绑定它的上游不参与转发）
	Online      enum.Online  `gorm:"column:online;size:5" json:"online" xml:"online"`                     // 在线状态
	LastCheckAt uint         `gorm:"column:last_check_at" json:"last_check_at" xml:"last_check_at"`       // 最近健康检查时间（Unix 秒）
	Created     uint         `gorm:"column:created" json:"-" xml:"-"`                                     // 创建时间（json:- 不输出）
	Updated     uint         `gorm:"column:updated" json:"-" xml:"-"`                                     // 更新时间（json:- 不输出）
}

// TableName 表名
func (Node) TableName() string { return `upstream_node` }

// ApplyDefaults 新建节点时的业务默认值规范化
func (m *Node) ApplyDefaults() {
	m.Protocol = m.Protocol.Normalize()
	if len(m.Status) == 0 {
		m.Status = enum.Enabled
	}
	if len(m.Online) == 0 {
		m.Online = enum.OnlineOff
	}
}

// NodeBind 上游与后端节点的绑定关系。
// 权重与备用节点在绑定上配置（同一节点在不同上游中可有不同权重）；
// 上游编辑以「整体重建绑定」语义提交。
type NodeBind struct {
	Id           uint        `gorm:"primaryKey;column:id" json:"id" xml:"id"`                                                                        // 主键ID
	UpstreamUuid string      `gorm:"column:upstream_uuid;size:36;index;uniqueIndex:idx_upstream_node_pair" json:"upstream_uuid" xml:"upstream_uuid"` // 所属上游组UUID
	NodeUuid     string      `gorm:"column:node_uuid;size:36;index;uniqueIndex:idx_upstream_node_pair" json:"node_uuid" xml:"node_uuid"`             // 节点资源UUID
	Weight       int         `gorm:"column:weight" json:"weight" xml:"weight"`                                                                       // 权重
	Backup       enum.Switch `gorm:"column:backup;size:5" json:"backup" xml:"backup"`                                                                // 是否备用节点（on/off）
	Created      uint        `gorm:"column:created" json:"created" xml:"created"`                                                                    // 创建时间（Unix 秒）
}

// TableName 表名
func (NodeBind) TableName() string { return `upstream_node_bind` }

// ApplyDefaults 新建绑定时的业务默认值规范化
func (m *NodeBind) ApplyDefaults() {
	if m.Weight == 0 {
		m.Weight = 1
	}
	if len(m.Backup) == 0 {
		m.Backup = enum.Off
	}
}

// Dial 节点的 host:port 形式地址（上游渲染与展示的统一出口）
func (m *Node) Dial() string {
	return formatDial(m.Address, m.Port)
}

// formatDial 拼装 host:port（host 已带端口时原样返回；IPv6 自动加方括号）
func formatDial(address string, port int) string {
	address = strings.TrimSpace(address)
	if strings.Compare(address, ``) == 0 {
		return ``
	}
	if _, _, err := net.SplitHostPort(address); err == nil {
		return address
	}
	if strings.HasPrefix(address, `unix:`) || strings.HasPrefix(address, `$`) {
		return address
	}
	if port <= 0 {
		return address
	}
	return net.JoinHostPort(address, strconv.Itoa(port))
}
