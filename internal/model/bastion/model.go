// model.go 堡垒机域的落库实体、领域枚举与领域方法。
//
// 「堡垒机」场景下，面板集中托管一批远端服务器：记录连接地址与登录凭据
// （密码或私钥），由面板代用户发起 SSH 连接，用户无需在本地保存私钥。
//
// 凭据策略：
//   - RememberCredential 为真（默认）：密码 / 私钥 / 私钥口令以密文托管；
//   - RememberCredential 为假：不落任何凭据，连接时临时输入，用完即销毁。
//
// 安全约定：托管凭据一律密文存储，接口不回传明文；配合安全码门禁放行连接。
package bastion

import "strings"

// HostGroup 堡垒机主机分组。
//
// 分组是独立实体（支持空分组与统一管理），主机通过 group_uuid 关联；
// 重命名 / 删除分组时由服务层级联更新 host 表的 group_uuid。
type HostGroup struct {
	Id      uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                 // 主键ID
	Uuid    string `gorm:"column:uuid;size:36;uniqueIndex" json:"uuid" xml:"uuid"`  // 全局标识（UUIDv7）
	Name    string `gorm:"column:name;size:100;uniqueIndex" json:"name" xml:"name"` // 分组名称（唯一）
	Created uint   `gorm:"column:created" json:"created" xml:"created"`             // 创建时间（Unix 秒）
	Updated uint   `gorm:"column:updated" json:"updated" xml:"updated"`             // 更新时间（Unix 秒）
}

// TableName 表名
func (HostGroup) TableName() string { return `ssh_host_group` }

// Host 堡垒机受管 SSH 主机。
//
// 「堡垒机」场景下，面板集中托管一批远端服务器：记录连接地址与登录凭据
// （密码或私钥），由面板代用户发起 SSH 连接，用户无需在本地保存私钥。
//
// 凭据策略：
//   - RememberCredential 为真（默认）：密码 / 私钥 / 私钥口令以密文托管，
//     连接时面板自动使用托管凭据；
//   - RememberCredential 为假：不落任何凭据，用户在每次发起连接时临时输入，
//     凭据仅随一次性连接票据在内存中短暂存在，使用完即销毁。
//
// 安全约定：
//   - 托管的密码 / 私钥 / 私钥口令一律以密文存储（见 backend/service/bastion/crypto.go），
//     数据库中不存在明文凭据；
//   - 接口返回时不回传任何凭据明文，仅以 auth_type + has_password / has_key 描述；
//   - 配合「安全码」门禁（model.Security），校验通过后才允许发起连接。
type Host struct {
	Id                 uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                                                      // 主键ID
	Uuid               string `gorm:"column:uuid;size:36;uniqueIndex" json:"uuid" xml:"uuid"`                                       // 全局标识（UUIDv7）
	Name               string `gorm:"column:name;size:100" json:"name" xml:"name"`                                                  // 主机名称（唯一）
	Host               string `gorm:"column:host;size:255" json:"host" xml:"host"`                                                  // 主机地址（IP 或域名）
	Port               int    `gorm:"column:port" json:"port" xml:"port"`                                                           // SSH 端口，默认 22
	Username           string `gorm:"column:username;size:100" json:"username" xml:"username"`                                      // 登录用户名
	AuthType           string `gorm:"column:auth_type;size:20" json:"auth_type" xml:"auth_type"`                                    // password=密码 key=私钥
	RememberCredential *bool  `gorm:"column:remember_credential;default:true" json:"remember_credential" xml:"remember_credential"` // 是否托管凭据；false=连接时手动输入
	Password           string `gorm:"column:password;size:1024" json:"-" xml:"-"`                                                   // 登录密码（密文）
	PrivateKey         string `gorm:"column:private_key;type:text" json:"-" xml:"-"`                                                // 私钥内容（密文）
	Passphrase         string `gorm:"column:passphrase;size:1024" json:"-" xml:"-"`                                                 // 私钥口令（密文，可选）
	GroupUuid          string `gorm:"column:group_uuid;size:36;index:idx_ssh_host_group_fk" json:"group_uuid" xml:"group_uuid"`     // 所属分组UUID（空=未分组）
	Remark             string `gorm:"column:remark;size:255" json:"remark" xml:"remark"`                                            // 备注
	Status             string `gorm:"column:status;size:20" json:"status" xml:"status"`                                             // online / offline / unknown
	LastCheckAt        uint   `gorm:"column:last_check_at" json:"last_check_at" xml:"last_check_at"`                                // 最近连通性检测时间
	LastError          string `gorm:"column:last_error;size:500" json:"last_error" xml:"last_error"`                                // 最近检测失败原因
	Created            uint   `gorm:"column:created" json:"created" xml:"created"`                                                  // 创建时间（Unix 秒）
	Updated            uint   `gorm:"column:updated" json:"updated" xml:"updated"`                                                  // 更新时间（Unix 秒）
}

// IsRememberCredential 是否托管登录凭据（nil 视为默认值 true）
func (m *Host) IsRememberCredential() bool {
	return m.RememberCredential == nil || *m.RememberCredential
}

// HasCredential 是否已配置可用的托管凭据
func (m *Host) HasCredential() bool {
	return strings.Compare(m.Password, ``) != 0 || strings.Compare(m.PrivateKey, ``) != 0
}

// TableName 表名
func (Host) TableName() string { return `ssh_host` }

// 认证方式取值
const (
	// AuthPassword 密码认证
	AuthPassword = `password`
	// AuthKey 私钥认证
	AuthKey = `key`
)

// ValidAuthType 校验认证方式取值
func ValidAuthType(v string) bool {
	return strings.EqualFold(v, AuthPassword) || strings.EqualFold(v, AuthKey)
}

// ApplyDefaults 新建主机时的默认值规范化
func (m *Host) ApplyDefaults() {
	m.Name = strings.TrimSpace(m.Name)
	m.Host = strings.TrimSpace(m.Host)
	m.Username = strings.TrimSpace(m.Username)
	m.GroupUuid = strings.TrimSpace(m.GroupUuid)
	if m.Port <= 0 || m.Port > 65535 {
		m.Port = 22
	}
	if strings.Compare(m.AuthType, ``) == 0 {
		m.AuthType = AuthPassword
	}
	if strings.Compare(m.Status, ``) == 0 {
		m.Status = `unknown`
	}
}
