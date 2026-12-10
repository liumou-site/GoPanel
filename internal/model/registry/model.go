// Package registry Docker 镜像仓库域的落库实体与查询契约。
//
// 镜像仓库（registry）是面板托管的镜像源：记录仓库地址与登录凭据，
// 供连通性检测及后续拉取 / 推送私有镜像时构造认证信息。
//
// 安全约定：
//   - 登录密码一律密文存储（service/docker 的 registry 加解密包装，
//     上下文 secret.ContextRegistryCredential），数据库中不存在明文；
//   - 接口不回传密码明文，仅以 has_auth 描述是否已配置凭据。
package registry

// Registry Docker 镜像仓库。
type Registry struct {
	Id       uint     `gorm:"primaryKey;column:id" json:"id" xml:"id"`                 // 主键ID
	Name     string   `gorm:"column:name;size:100;uniqueIndex" json:"name" xml:"name"` // 名称（唯一）
	URL      string   `gorm:"column:url;size:255" json:"url" xml:"url"`                // 仓库地址（host[:port]，不含协议与路径）
	Protocol Protocol `gorm:"column:protocol;size:10" json:"protocol" xml:"protocol"`  // https（默认）/ http
	Auth     bool     `gorm:"column:auth" json:"auth" xml:"auth"`                      // 是否启用认证
	Username string   `gorm:"column:username;size:100" json:"username" xml:"username"` // 登录用户名（auth 启用时）
	Password string   `gorm:"column:password;size:1024" json:"-" xml:"-"`              // 登录密码（密文，接口不回传）
	// 访问状态与登录状态分开记录：网络可达不代表凭据有效，反之亦然。
	NetworkStatus  CheckStatus `gorm:"column:network_status;size:20" json:"network_status" xml:"network_status"`     // 网络访问状态
	NetworkMessage string      `gorm:"column:network_message;size:500" json:"network_message" xml:"network_message"` // 网络访问检测说明
	AuthStatus     CheckStatus `gorm:"column:auth_status;size:20" json:"auth_status" xml:"auth_status"`              // 登录状态
	AuthMessage    string      `gorm:"column:auth_message;size:500" json:"auth_message" xml:"auth_message"`          // 登录认证检测说明
	Created        uint        `gorm:"column:created" json:"created" xml:"created"`                                  // 创建时间（Unix 秒）
	Updated        uint        `gorm:"column:updated" json:"updated" xml:"updated"`                                  // 更新时间（Unix 秒）
}

// TableName 表名
func (Registry) TableName() string { return `docker_registry` }

// Protocol 仓库访问协议。
type Protocol string

// 协议取值
const (
	// ProtocolHTTPS HTTPS 协议（默认）
	ProtocolHTTPS Protocol = `https`
	// ProtocolHTTP HTTP 协议（daemon 需配置 insecure-registries 方可拉取）
	ProtocolHTTP Protocol = `http`
)

// Valid 校验协议取值。
func (p Protocol) Valid() bool {
	return p == ProtocolHTTPS || p == ProtocolHTTP
}

// CheckStatus 单路（网络 / 登录）检测状态。
type CheckStatus string

// 检测状态取值
const (
	// StatusSuccess 检测通过
	StatusSuccess CheckStatus = `success`
	// StatusFail 检测失败
	StatusFail CheckStatus = `fail`
	// StatusUnknown 尚未检测
	StatusUnknown CheckStatus = `unknown`
	// StatusNotRequired 匿名仓库无需登录认证
	StatusNotRequired CheckStatus = `not_required`
)

// QueryRequest 仓库查询条件。
type QueryRequest struct {
	Id      uint   // 按主键
	Name    string // 按名称精确匹配
	Keyword string // 名称 / 地址模糊匹配
}
