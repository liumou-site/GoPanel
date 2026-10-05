// model.go DNS 账号域的落库实体、领域枚举与领域方法。
//
// 用途：托管各 DNS 服务商的 API 凭据（阿里云 / DNSPod / Cloudflare / 华为云 …），
// 供 ACME DNS-01 自动签发、DDNS 记录更新等场景按需取用。
//
// 安全约定：
//   - 凭据字段（AccessKey Secret、API Token、Cloudflare API Key 等）一律密文落库，
//     数据库中不存在明文；
//   - 列表与详情接口只回传配置状态（是否已配置 / 脱敏预览），不回传明文；
//   - 留空表示沿用上次保存的值，实现「不改凭据即可保存其他字段」。
package dnsaccount

import "strings"

// Account 云平台 DNS 账号（厂商凭据托管）。
//
// 用途：托管各 DNS 服务商的 API 凭据（阿里云 / DNSPod / Cloudflare / 华为云 …），
// 供后续 ACME DNS-01 自动签发、DDNS 记录更新等场景按需取用。
//
// 安全约定：
//   - 凭据字段（AWS AccessKey Secret、API Token、Cloudflare API Key 等）一律密文落库
//     （见 backend/service/bastion/crypto.go），数据库中不存在明文；
//   - 列表与详情接口只回传配置状态（是否已配置 / 脱敏预览），不回传明文；
//   - 留空表示沿用上次保存的值，实现「不改凭据即可保存其他字段」。
type Account struct {
	Id           uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                                // 主键ID
	Uuid         string `gorm:"column:uuid;size:36;uniqueIndex" json:"uuid" xml:"uuid"`                 // 全局标识（UUIDv7）
	Name         string `gorm:"column:name;size:100" json:"name" xml:"name"`                            // 账号名称（唯一）
	Provider     string `gorm:"column:provider;size:30" json:"provider" xml:"provider"`                 // DNS 厂商：alidns/dnspod/cloudflare/huaweicloud/namesilo
	CertProvider string `gorm:"column:cert_provider;size:30" json:"cert_provider" xml:"cert_provider"`  // 证书平台：acme（ACME 标准协议，默认）/ 各云厂商证书服务
	CertEndpoint string `gorm:"column:cert_endpoint;size:255" json:"cert_endpoint" xml:"cert_endpoint"` // 证书平台 ACME 目录地址（自定义/代理网关时填写）
	AccessKey    string `gorm:"column:access_key;size:255" json:"access_key" xml:"access_key"`          // AccessKey ID / Token ID / 邮箱（部分厂商）
	AccessSecret string `gorm:"column:access_secret;size:1024" json:"-" xml:"-"`                        // AccessKey Secret（密文）
	APIToken     string `gorm:"column:api_token;size:1024" json:"-" xml:"-"`                            // API Token / 登录令牌（密文）
	Region       string `gorm:"column:region;size:60" json:"region" xml:"region"`                       // 地域（华为云等需要）
	Remark       string `gorm:"column:remark;size:255" json:"remark" xml:"remark"`                      // 备注
	Enabled      string `gorm:"column:enabled;size:10" json:"enabled" xml:"enabled"`                    // on=启用 off=停用
	// 连接状态（由「测试连接」或后台定时检测回写，列表直接展示）
	ConnStatus  string `gorm:"column:conn_status;size:20" json:"conn_status" xml:"conn_status"`     // unknown=未检测 ok=连通 fail=失败
	ConnMessage string `gorm:"column:conn_message;size:500" json:"conn_message" xml:"conn_message"` // 最近一次检测结果描述（失败时为厂商错误摘要）
	ConnLatency int64  `gorm:"column:conn_latency" json:"conn_latency" xml:"conn_latency"`          // 最近一次检测耗时（毫秒）
	ConnChecked uint   `gorm:"column:conn_checked" json:"conn_checked" xml:"conn_checked"`          // 最近一次检测时间（Unix 秒，0 表示从未检测）
	Created     uint   `gorm:"column:created" json:"created" xml:"created"`                         // 创建时间（Unix 秒）
	Updated     uint   `gorm:"column:updated" json:"updated" xml:"updated"`                         // 更新时间（Unix 秒）
}

// 连接状态取值（dns_account.conn_status）
const (
	// ConnStatusUnknown 尚未检测
	ConnStatusUnknown = `unknown`
	// ConnStatusOK 连接正常
	ConnStatusOK = `ok`
	// ConnStatusFail 连接失败
	ConnStatusFail = `fail`
)

// ConnStatusNames 连接状态展示名
var ConnStatusNames = map[string]string{
	ConnStatusUnknown: `未检测`,
	ConnStatusOK:      `正常`,
	ConnStatusFail:    `异常`,
}

// ConnStatusName 连接状态展示名（未知取值回退「未检测」）
func ConnStatusName(v string) string {
	if name, ok := ConnStatusNames[v]; ok {
		return name
	}
	return ConnStatusNames[ConnStatusUnknown]
}

// TableName 表名
func (Account) TableName() string { return `dns_account` }

// 支持的证书平台（签发渠道）。
//
// 面板不把「Let's Encrypt」写死为唯一渠道：默认走 ACME 标准协议，
// 目录地址可指向任意兼容 ACME 的证书服务（云厂商托管 ACME、自建/代理网关等），
// 从而避免服务器直连境外 CA 时的网络问题。
const (
	// CertProviderACME 标准 ACME 协议（目录地址由证书上的 CA 配置决定）
	CertProviderACME = `acme`
	// CertProviderAliyun 阿里云数字证书服务
	CertProviderAliyun = `aliyun_cas`
	// CertProviderTencent 腾讯云 SSL 证书服务
	CertProviderTencent = `tencent_ssl`
	// CertProviderHuawei 华为云 SSL 证书服务
	CertProviderHuawei = `huawei_ccm`
	// CertProviderVolcengine 火山引擎证书中心
	CertProviderVolcengine = `volcengine_cert`
	// CertProviderCustom 自定义 ACME 网关
	CertProviderCustom = `custom_acme`
)

// CertProviderItem 证书平台元信息
type CertProviderItem struct {
	Value      string `json:"value"`       // 档位
	Label      string `json:"label"`       // 展示名
	Endpoint   string `json:"endpoint"`    // CA目录地址
	SupportDNS bool   `json:"support_dns"` // 是否依赖 DNS-01（需要 DNS 账号凭据）
	Desc       string `json:"desc"`        // 描述
}

// CertProviders 证书平台列表
var CertProviders = []*CertProviderItem{
	{Value: CertProviderACME, Label: `ACME 标准协议`, SupportDNS: true, Desc: `按证书上的 CA 目录发起 DNS-01 签发，可指向任意兼容 ACME 的服务`},
	{Value: CertProviderAliyun, Label: `阿里云数字证书`, SupportDNS: true, Desc: `通过阿里云 DNS 凭据完成 DNS-01 验证后换取证书`},
	{Value: CertProviderTencent, Label: `腾讯云 SSL 证书`, SupportDNS: true, Desc: `通过 DNSPod 凭据完成 DNS-01 验证后换取证书`},
	{Value: CertProviderHuawei, Label: `华为云 SSL 证书`, SupportDNS: true, Desc: `通过华为云 DNS 凭据完成 DNS-01 验证后换取证书`},
	{Value: CertProviderVolcengine, Label: `火山引擎证书中心`, SupportDNS: true, Desc: `通过 DNS 凭据完成 DNS-01 验证后换取证书`},
	{Value: CertProviderCustom, Label: `自定义 ACME 网关`, SupportDNS: true, Desc: `自建或代理的 ACME 目录地址，用于打通内网到 CA 的链路`},
}

// ValidCertProvider 校验证书平台取值
func ValidCertProvider(v string) bool {
	for _, item := range CertProviders {
		if item.Value == v {
			return true
		}
	}
	return false
}

// CertProviderName 证书平台展示名（未知值回退 ACME 标准协议）
func CertProviderName(v string) string {
	for _, item := range CertProviders {
		if item.Value == v {
			return item.Label
		}
	}
	return CertProviderName(CertProviderACME)
}

// 支持的 DNS 厂商
const (
	// ProviderAliyun 阿里云 DNS
	ProviderAliyun = `alidns`
	// ProviderDNSPod DNSPod（腾讯云）
	ProviderDNSPod = `dnspod`
	// ProviderCloudflare Cloudflare
	ProviderCloudflare = `cloudflare`
	// ProviderHuaweiCloud 华为云 DNS
	ProviderHuaweiCloud = `huaweicloud`
	// ProviderNamesilo NameSilo（NAMEcheap 同类，仅需 API Key）
	ProviderNamesilo = `namesilo`
)

// Providers 全部支持的厂商（顺序即前端下拉展示顺序）
var Providers = []string{
	ProviderAliyun,
	ProviderDNSPod,
	ProviderCloudflare,
	ProviderHuaweiCloud,
	ProviderNamesilo,
}

// ProviderNames 厂商展示名
var ProviderNames = map[string]string{
	ProviderAliyun:      `阿里云 DNS`,
	ProviderDNSPod:      `DNSPod（腾讯云）`,
	ProviderCloudflare:  `Cloudflare`,
	ProviderHuaweiCloud: `华为云 DNS`,
	ProviderNamesilo:    `NameSilo`,
}

// ValidProvider 校验厂商取值
func ValidProvider(v string) bool {
	_, ok := ProviderNames[v]
	return ok
}

// ProviderName 厂商展示名（未知厂商回退原值）
func ProviderName(v string) string {
	if name, ok := ProviderNames[v]; ok {
		return name
	}
	return v
}

// ApplyDefaults 新建账号时的默认值规范化
func (m *Account) ApplyDefaults() {
	m.Name = strings.TrimSpace(m.Name)
	m.Provider = strings.ToLower(strings.TrimSpace(m.Provider))
	m.AccessKey = strings.TrimSpace(m.AccessKey)
	m.Region = strings.TrimSpace(m.Region)
	m.Remark = strings.TrimSpace(m.Remark)
	if m.Enabled == `` {
		m.Enabled = `on`
	}
	if m.CertProvider == `` {
		m.CertProvider = CertProviderACME
	}
	if m.ConnStatus == `` {
		m.ConnStatus = ConnStatusUnknown
	}
}
