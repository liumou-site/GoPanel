// model.go SSL 证书域的落库实体、领域枚举与领域方法。
//
// 设计要点：
//   - 证书与站点解耦：证书独立成实体，可被多个反向代理站点复用（站点经
//     ssl_cert_uuid 引用），避免「一站点一份证书、续期要逐个站点改」的问题；
//   - 支持两种来源：自有私有 CA 签发（内置生成）与外购/上级 CA 签发（手工粘贴）；
//   - 不落私钥：仅保存证书链的元数据（域名、序列号、指纹、有效期），
//     私钥与证书 PEM 由面板私有 CA 按需签发/读取，避免明文密钥入库。
package certificate

import (
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/model/enum"
	"cnb.cool/liumou178/GoPanel/internal/util"
)

// Certificate 托管 SSL 证书实体。
type Certificate struct {
	Id          uint        `gorm:"primaryKey;column:id" json:"id" xml:"id"`                          // 主键ID
	Uuid        string      `gorm:"column:uuid;size:36;uniqueIndex" json:"uuid" xml:"uuid"`           // 全局标识（UUIDv7）
	Name        string      `gorm:"column:name;size:100" json:"name" xml:"name"`                      // 证书名称（唯一，作为导出文件名）
	Domains     string      `gorm:"column:domains;size:500" json:"domains" xml:"domains"`             // 覆盖域名（逗号分隔）
	Source      string      `gorm:"column:source;size:20" json:"source" xml:"source"`                 // internal=面板私有 CA 签发 manual=手工导入
	Issuer      string      `gorm:"column:issuer;size:255" json:"issuer" xml:"issuer"`                // 签发者（CN）
	Serial      string      `gorm:"column:serial;size:120" json:"serial" xml:"serial"`                // 序列号（十六进制）
	Fingerprint string      `gorm:"column:fingerprint;size:120" json:"fingerprint" xml:"fingerprint"` // SHA-256 指纹
	NotBefore   uint        `gorm:"column:not_before" json:"not_before" xml:"not_before"`             // 生效时间（Unix 秒）
	NotAfter    uint        `gorm:"column:not_after" json:"not_after" xml:"not_after"`                // 到期时间（Unix 秒）
	KeyType     string      `gorm:"column:key_type;size:20" json:"key_type" xml:"key_type"`           // RSA 密钥位数，如 2048 / 4096
	CertPEM     string      `gorm:"column:cert_pem;type:text" json:"cert_pem" xml:"cert_pem"`         // 证书链 PEM
	AutoRenew   enum.Switch `gorm:"column:auto_renew;size:10" json:"auto_renew" xml:"auto_renew"`     // 是否允许一键续期
	// 以下为 ACME（Let's Encrypt 等 CA）自动签发相关字段
	CA             string `gorm:"column:ca;size:30" json:"ca" xml:"ca"`                                                 // ACME CA 标识（letsencrypt/zerossl/...，见 CAs）
	CAEndpoint     string `gorm:"column:ca_endpoint;size:255" json:"ca_endpoint" xml:"ca_endpoint"`                     // 自定义 ACME 目录地址（为空时按 CA 标识取默认值）
	DNSAccountUuid string `gorm:"column:dns_account_uuid;size:36;index" json:"dns_account_uuid" xml:"dns_account_uuid"` // 引用 dns_account.uuid（DNS-01 验证凭据）
	ACMEEmail      string `gorm:"column:acme_email;size:120" json:"acme_email" xml:"acme_email"`                        // ACME 账号邮箱（可选）
	LastRenewed    uint   `gorm:"column:last_renewed" json:"last_renewed" xml:"last_renewed"`                           // 最近一次自动续期时间（Unix 秒）
	LastError      string `gorm:"column:last_error;size:500" json:"last_error" xml:"last_error"`                        // 最近一次签发/续期失败原因（成功时清空）
	Remark         string `gorm:"column:remark;size:255" json:"remark" xml:"remark"`                                    // 备注
	Created        uint   `gorm:"column:created" json:"created" xml:"created"`                                          // 创建时间（Unix 秒）
	Updated        uint   `gorm:"column:updated" json:"updated" xml:"updated"`                                          // 更新时间（Unix 秒）

	// KeyPEM 仅用于签发过程中的内存传递，不落库（私钥由面板按 0600 落盘保管）
	KeyPEM string `gorm:"-" json:"-" xml:"-"`
}

// TableName 表名
func (Certificate) TableName() string { return `ssl_certificate` }

// 证书来源取值
const (
	// CertSourceInternal 面板私有 CA 签发
	CertSourceInternal = `internal`
	// CertSourceManual 手工导入（上级 CA / 商业证书）
	CertSourceManual = `manual`
	// CertSourceACME ACME 云平台自动签发（如 Let's Encrypt）
	CertSourceACME = `acme`
)

// ValidCertSource 校验证书来源取值
func ValidCertSource(v string) bool {
	return strings.Compare(v, CertSourceInternal) == 0 || strings.Compare(v, CertSourceManual) == 0 || strings.Compare(v, CertSourceACME) == 0
}

// ApplyDefaults 新建证书时的默认值规范化
func (m *Certificate) ApplyDefaults() {
	m.Name = strings.TrimSpace(m.Name)
	m.Domains = NormalizeDomains(m.Domains)
	m.Source = strings.ToLower(strings.TrimSpace(m.Source))
	if strings.Compare(m.Source, ``) == 0 {
		m.Source = CertSourceInternal
	}
	if !m.AutoRenew.Valid() {
		m.AutoRenew = enum.On
	}
	if strings.Compare(m.KeyType, ``) == 0 {
		m.KeyType = `2048`
	}
	if strings.EqualFold(m.Source, CertSourceACME) && strings.Compare(m.CA, ``) == 0 {
		m.CA = LetsEncrypt
	}
}

// DomainList 证书覆盖域名的切片形式
func (m *Certificate) DomainList() []string {
	if strings.Compare(strings.TrimSpace(m.Domains), ``) == 0 {
		return []string{}
	}
	parts := strings.Split(m.Domains, `,`)
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if strings.Compare(part, ``) != 0 {
			out = append(out, part)
		}
	}
	return out
}

// MatchesDomain 判断证书是否覆盖指定域名（支持 *.example.com 通配）
func (m *Certificate) MatchesDomain(domain string) bool {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if strings.Compare(domain, ``) == 0 {
		return true
	}
	for _, item := range m.DomainList() {
		item = strings.ToLower(item)
		if strings.EqualFold(item, domain) {
			return true
		}
		if strings.HasPrefix(item, `*.`) {
			suffix := item[1:] // .example.com
			if strings.HasSuffix(domain, suffix) && strings.Count(domain, `.`) == strings.Count(suffix, `.`) {
				return true
			}
		}
	}
	return false
}

// Expired 证书是否已过期
func (m *Certificate) Expired() bool {
	return m.NotAfter > 0 && m.NotAfter <= util.ToUint(time.Now().Unix())
}

// ExpiringIn 距离到期剩余天数（已过期返回负数；未设置有效期返回 -1）
func (m *Certificate) ExpiringIn() int {
	if m.NotAfter == 0 {
		return -1
	}
	remaining := util.ToInt64(m.NotAfter) - time.Now().Unix()
	return int(remaining / 86400)
}

// NormalizeDomains 归一化域名列表：去空白、小写化、去重、逗号分隔
func NormalizeDomains(raw string) string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == ';' || r == '\n'
	})
	seen := make(map[string]bool, len(fields))
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		host := strings.ToLower(strings.TrimSpace(field))
		if strings.Compare(host, ``) == 0 || seen[host] {
			continue
		}
		seen[host] = true
		out = append(out, host)
	}
	return strings.Join(out, `,`)
}
