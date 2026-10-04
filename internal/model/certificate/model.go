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
)

// Certificate 托管 SSL 证书实体。
type Certificate struct {
	Id          uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                          // 主键ID
	Uuid        string `gorm:"column:uuid;size:36;uniqueIndex" json:"uuid" xml:"uuid"`           // 全局标识（UUIDv7）
	Name        string `gorm:"column:name;size:100" json:"name" xml:"name"`                      // 证书名称（唯一，作为导出文件名）
	Domains     string `gorm:"column:domains;size:500" json:"domains" xml:"domains"`             // 覆盖域名（逗号分隔）
	Source      string `gorm:"column:source;size:20" json:"source" xml:"source"`                 // internal=面板私有 CA 签发 manual=手工导入
	Issuer      string `gorm:"column:issuer;size:255" json:"issuer" xml:"issuer"`                // 签发者（CN）
	Serial      string `gorm:"column:serial;size:120" json:"serial" xml:"serial"`                // 序列号（十六进制）
	Fingerprint string `gorm:"column:fingerprint;size:120" json:"fingerprint" xml:"fingerprint"` // SHA-256 指纹
	NotBefore   uint   `gorm:"column:not_before" json:"not_before" xml:"not_before"`             // 生效时间（Unix 秒）
	NotAfter    uint   `gorm:"column:not_after" json:"not_after" xml:"not_after"`                // 到期时间（Unix 秒）
	KeyType     string `gorm:"column:key_type;size:20" json:"key_type" xml:"key_type"`           // RSA 密钥位数，如 2048 / 4096
	CertPEM     string `gorm:"column:cert_pem;type:text" json:"cert_pem" xml:"cert_pem"`         // 证书链 PEM
	AutoRenew   string `gorm:"column:auto_renew;size:10" json:"auto_renew" xml:"auto_renew"`     // 是否允许一键续期（on/off）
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
	return v == CertSourceInternal || v == CertSourceManual || v == CertSourceACME
}

// ApplyDefaults 新建证书时的默认值规范化
func (m *Certificate) ApplyDefaults() {
	m.Name = strings.TrimSpace(m.Name)
	m.Domains = NormalizeDomains(m.Domains)
	m.Source = strings.ToLower(strings.TrimSpace(m.Source))
	if m.Source == `` {
		m.Source = CertSourceInternal
	}
	if m.AutoRenew == `` {
		m.AutoRenew = `on`
	}
	if m.KeyType == `` {
		m.KeyType = `2048`
	}
	if m.Source == CertSourceACME && m.CA == `` {
		m.CA = LetsEncrypt
	}
}

// ACME CA 标识（托管证书可通过任一 CA 的 ACME 服务签发）
const (
	// LetsEncrypt Let's Encrypt（生产环境，需服务端可访问 CA 目录）
	LetsEncrypt = `letsencrypt`
	// LetsEncryptStaging Let's Encrypt 测试环境（不受速率限制，用于联调）
	LetsEncryptStaging = `letsencrypt_staging`
	// ZeroSSL ZeroSSL
	ZeroSSL = `zerossl`
	// Google Google Trust Services
	Google = `google`
	// Custom 自定义 ACME 目录地址（国内厂商 / 自建 / 内网代理网关）
	Custom = `custom`
)

// CAs 内置 CA 列表（顺序即前端下拉展示顺序）
//
// 说明：本列表只提供「目录地址」维度的内置常量，实际签发请求由服务层发起。
// 若面板所在网络无法直连境外 CA（Let's Encrypt 等），可在证书上把 CA 选为
// custom 并填写国内厂商或自建 ACME 网关的目录地址，全程走该网关完成签发。
// CA ACME 服务端元信息。
type CA struct {
	Value    string `json:"value"`    // 档位
	Label    string `json:"label"`    // 展示名
	Endpoint string `json:"endpoint"` // CA目录地址
	Desc     string `json:"desc"`     // 描述
}

var CAs = []*CA{
	{Value: LetsEncrypt, Label: `Let's Encrypt`, Endpoint: `https://acme-v02.api.letsencrypt.org/directory`, Desc: `免费证书，需服务器可访问 CA 目录`},
	{Value: LetsEncryptStaging, Label: `Let's Encrypt Staging`, Endpoint: `https://acme-staging-v02.api.letsencrypt.org/directory`, Desc: `测试环境，无速率限制，签出的证书不受信任`},
	{Value: ZeroSSL, Label: `ZeroSSL`, Endpoint: `https://acme.zerossl.com/v2/DV90`, Desc: `免费 DV 证书`},
	{Value: Google, Label: `Google Trust Services`, Endpoint: `https://dv.acme-v02.api.pki.goog/directory`, Desc: `免费 DV 证书`},
	{Value: Custom, Label: `自定义 ACME 目录`, Endpoint: ``, Desc: `填写自建/代理 ACME 服务的目录地址，避免直连境外 CA`},
}

// CAEndpoint 返回 CA 标识对应的 ACME 目录地址（未命中返回空串）
func CAEndpoint(ca string) string {
	ca = strings.TrimSpace(ca)
	for _, item := range CAs {
		if item.Value == ca {
			return item.Endpoint
		}
	}
	return ``
}

// CAName CA 展示名（未知值回退原值）
func CAName(ca string) string {
	ca = strings.TrimSpace(ca)
	for _, item := range CAs {
		if item.Value == ca {
			return item.Label
		}
	}
	return ca
}

// ValidCA 校验 CA 标识
func ValidCA(ca string) bool {
	return CAEndpoint(ca) != `` || ca == Custom
}

// DomainList 证书覆盖域名的切片形式
func (m *Certificate) DomainList() []string {
	if strings.TrimSpace(m.Domains) == `` {
		return []string{}
	}
	parts := strings.Split(m.Domains, `,`)
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != `` {
			out = append(out, part)
		}
	}
	return out
}

// MatchesDomain 判断证书是否覆盖指定域名（支持 *.example.com 通配）
func (m *Certificate) MatchesDomain(domain string) bool {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == `` {
		return true
	}
	for _, item := range m.DomainList() {
		item = strings.ToLower(item)
		if item == domain {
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
	return m.NotAfter > 0 && m.NotAfter <= uint(time.Now().Unix())
}

// ExpiringIn 距离到期剩余天数（已过期返回负数；未设置有效期返回 -1）
func (m *Certificate) ExpiringIn() int {
	if m.NotAfter == 0 {
		return -1
	}
	remaining := int64(m.NotAfter) - time.Now().Unix()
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
		if host == `` || seen[host] {
			continue
		}
		seen[host] = true
		out = append(out, host)
	}
	return strings.Join(out, `,`)
}
