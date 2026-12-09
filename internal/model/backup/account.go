// account.go 备份账号实体。
//
// 备份账号描述「备份产物存到哪里」：LOCAL（本地磁盘，内置）与 S3
// （S3 / MinIO / COS / OSS 等 S3 兼容对象存储，通过 Endpoint 接入）。
// AccessKey / SecretKey 以密文入库（secret.ContextBackupCredential 域）。
package backup

import (
	"errors"
	"strings"
)

// 账号领域错误
var (
	// ErrInvalidAccountType 不支持的账号类型
	ErrInvalidAccountType = errors.New(`不支持的备份账号类型`)
	// ErrInvalidAccountName 账号名不合法
	ErrInvalidAccountName = errors.New(`备份账号名不合法`)
	// ErrS3FieldsMissing S3 连接参数不完整
	ErrS3FieldsMissing = errors.New(`S3 账号必须填写 Endpoint、Bucket、AccessKey 与 SecretKey`)
)

// 账号类型
const (
	// AccountTypeLocal 本地磁盘（内置账号，不可删除）
	AccountTypeLocal = `LOCAL`
	// AccountTypeS3 S3 兼容对象存储（含 MinIO / COS / OSS）
	AccountTypeS3 = `S3`
)

// 账号连通性状态（复用 record.go 的 StatusSuccess / StatusFailed，这里只补「未测试」）
const (
	// StatusUnknown 未测试
	StatusUnknown = `unknown`
)

// ValidAccountType 校验账号类型取值
func ValidAccountType(v string) bool {
	return strings.EqualFold(v, AccountTypeLocal) || strings.EqualFold(v, AccountTypeS3)
}

// BackupAccount 备份账号。
type BackupAccount struct {
	Id        uint   `gorm:"primaryKey;column:id" json:"id"`                      // 主键ID
	Name      string `gorm:"column:name;size:120;uniqueIndex" json:"name"`        // 名称（唯一）
	Type      string `gorm:"column:type;size:20;index" json:"type"`               // 类型：LOCAL / S3
	Endpoint  string `gorm:"column:endpoint;size:300" json:"endpoint"`            // S3 Endpoint（含端口，如 minio.example.com:9000）
	Region    string `gorm:"column:region;size:100" json:"region"`                // S3 Region（可空）
	Bucket    string `gorm:"column:bucket;size:200" json:"bucket"`                // S3 Bucket
	RootPath  string `gorm:"column:root_path;size:300" json:"root_path"`          // 根路径前缀（本地为目录、S3 为 key 前缀）
	AccessKey string `gorm:"column:access_key;size:500" json:"-" xml:"-"`         // 访问密钥 ID（密文，不对外输出）
	SecretKey string `gorm:"column:secret_key;size:500" json:"-" xml:"-"`         // 访问密钥 Secret（密文，不对外输出）
	PathStyle bool   `gorm:"column:path_style" json:"path_style"`                 // S3 是否使用 path-style 寻址（MinIO / 自建网关通常为 true）
	Enabled   bool   `gorm:"column:enabled;default:true" json:"enabled"`          // 启用（停用后不参与备份上传）
	Status    string `gorm:"column:status;size:20;default:unknown" json:"status"` // 连通性状态：unknown / ok / failed
	StatusMsg string `gorm:"column:status_msg;size:500" json:"status_msg"`        // 最近一次测试结果说明
	Remark    string `gorm:"column:remark;size:255" json:"remark"`                // 备注
	Created   uint   `gorm:"column:created" json:"created"`                       // 创建时间（Unix 秒）
	Updated   uint   `gorm:"column:updated" json:"updated"`                       // 修改时间（Unix 秒）
}

// TableName 表名
func (BackupAccount) TableName() string { return `backup_account` }

// IsLocal 是否本地账号
func (m *BackupAccount) IsLocal() bool { return strings.EqualFold(m.Type, AccountTypeLocal) }
