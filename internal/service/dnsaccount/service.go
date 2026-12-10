// Package dnsaccount 云平台 DNS 账号（厂商凭据）托管。
//
// 解决的问题：此前与 DNS 相关的凭据只有 dns-go 的两个环境变量，既不能在 Web 上配置，
// 也没有多厂商（阿里云 / DNSPod / Cloudflare / 华为云 …）凭据管理能力。
// 本包提供数据表 + 加密存储 + 启停管理的账号托管，作为 ACME DNS-01
// 自动签发与 DDNS 记录更新的凭据来源。
//
// 安全约定（与堡垒机凭据一致）：
//   - AccessKey Secret / API Token 经 AES-GCM 加密后落库，库中无明文；
//   - 接口只回传「是否已配置 / 脱敏前缀」，绝不回传明文；
//   - 编辑时留空表示沿用原值。
package dnsaccount

import (
	"errors"
	"strings"

	dnsaccountdata "cnb.cool/liumou178/GoPanel/internal/model/dnsaccount"
	"cnb.cool/liumou178/GoPanel/internal/model/enum"
)

// 业务错误哨兵
var (
	// ErrNotFound 账号不存在
	ErrNotFound = errors.New(`DNS 账号不存在`)
	// ErrInvalidInput 入参不合法
	ErrInvalidInput = errors.New(`参数不合法`)
	// ErrConflict 账号名称重复
	ErrConflict = errors.New(`DNS 账号名称已存在`)
	// ErrCredentialMissing 缺少必填凭据
	ErrCredentialMissing = errors.New(`缺少 API 凭据`)
)

// Service DNS 账号服务
type Service struct{}

// NewService 构建服务实例
func NewService() *Service { return &Service{} }

// Input 账号提交入参（凭据字段留空表示沿用原值）
type Input struct {
	Name         string      `json:"name"`          // 账号名称（唯一）
	Provider     string      `json:"provider"`      // DNS 厂商标识（aliyun/dnspod/cloudflare/huaweicloud/namesilo）
	AccessKey    string      `json:"access_key"`    // 访问密钥 ID（AK/AccessKey ID）
	AccessSecret string      `json:"access_secret"` // 访问密钥 Secret（落库加密，编辑留空沿用原值）
	APIToken     string      `json:"api_token"`     // API Token（Cloudflare/Namesilo 用，落库加密）
	Region       string      `json:"region"`        // 地域（华为云必填，如 cn-north-4）
	Remark       string      `json:"remark"`        // 备注
	Enabled      enum.Switch `json:"enabled"`       // 启停
	// 证书平台相关（用于云平台自动签发的渠道选择）
	CertProvider string `json:"cert_provider"` // 证书签发渠道（acme / 云厂商）
	CertEndpoint string `json:"cert_endpoint"` // 证书平台自定义接入端点
}

// View 账号视图（不含明文凭据）
type View struct {
	Id               uint        `json:"id"`                 // 主键 ID
	Uuid             string      `json:"uuid"`               // 全局标识（UUIDv7，前端按 uuid 调接口）
	Name             string      `json:"name"`               // 账号名称
	Provider         string      `json:"provider"`           // DNS 厂商标识
	ProviderName     string      `json:"provider_name"`      // 厂商显示名
	CertProvider     string      `json:"cert_provider"`      // 证书签发渠道
	CertProviderName string      `json:"cert_provider_name"` // 证书渠道显示名
	CertEndpoint     string      `json:"cert_endpoint"`      // 证书平台接入端点
	AccessKeyMask    string      `json:"access_key_mask"`    // 访问密钥脱敏预览（凭据字段不下发明文）
	Region           string      `json:"region"`             // 地域
	Remark           string      `json:"remark"`             // 备注
	Enabled          enum.Switch `json:"enabled"`            // 启停
	HasSecret        bool        `json:"has_secret"`         // 是否已保存 AccessSecret
	HasToken         bool        `json:"has_token"`          // 是否已保存 APIToken
	SecretMask       string      `json:"secret_mask"`        // AccessSecret 脱敏预览
	TokenMask        string      `json:"token_mask"`         // APIToken 脱敏预览
	ConnStatus       string      `json:"conn_status"`        // 连接状态：unknown/ok/fail
	ConnStatusName   string      `json:"conn_status_name"`   // 连接状态展示名
	ConnMessage      string      `json:"conn_message"`       // 最近一次检测结果描述
	ConnLatency      int64       `json:"conn_latency"`       // 最近一次检测耗时（毫秒）
	ConnChecked      uint        `json:"conn_checked"`       // 最近一次检测时间戳（秒，0 表示从未检测）
	Created          uint        `json:"created"`            // 创建时间戳（秒）
	Updated          uint        `json:"updated"`            // 更新时间戳（秒）
}

// CertProviders 全部支持的证书平台
func CertProviders() []*dnsaccountdata.CertProviderItem { return dnsaccountdata.CertProviders }

// initConnStatus 连接状态为空时回退「未检测」
func initConnStatus(v string) string {
	if strings.Compare(v, ``) == 0 {
		return dnsaccountdata.ConnStatusUnknown
	}
	return v
}

// initCertProvider 证书平台为空时回退标准 ACME
func initCertProvider(v string) string {
	if strings.Compare(v, ``) == 0 {
		return dnsaccountdata.CertProviderACME
	}
	return v
}

// NewView 由数据模型构建视图（含脱敏预览）
func NewView(m *dnsaccountdata.Account) *View {
	if m == nil {
		return nil
	}
	return &View{
		Id:               m.Id,
		Uuid:             m.Uuid,
		Name:             m.Name,
		Provider:         m.Provider,
		ProviderName:     dnsaccountdata.ProviderName(m.Provider),
		CertProvider:     initCertProvider(m.CertProvider),
		CertProviderName: dnsaccountdata.CertProviderName(m.CertProvider),
		CertEndpoint:     m.CertEndpoint,
		AccessKeyMask:    MaskTail(m.AccessKey, 4),
		Region:           m.Region,
		Remark:           m.Remark,
		Enabled:          m.Enabled,
		HasSecret:        strings.Compare(m.AccessSecret, ``) != 0,
		HasToken:         strings.Compare(m.APIToken, ``) != 0,
		SecretMask:       MaskTail(m.AccessSecret, 0),
		TokenMask:        MaskTail(m.APIToken, 4),
		ConnStatus:       initConnStatus(m.ConnStatus),
		ConnStatusName:   dnsaccountdata.ConnStatusName(m.ConnStatus),
		ConnMessage:      m.ConnMessage,
		ConnLatency:      m.ConnLatency,
		ConnChecked:      m.ConnChecked,
		Created:          m.Created,
		Updated:          m.Updated,
	}
}

// Providers 全部支持的厂商及其字段要求（DocsURL 为获取凭据的官方接入说明页）
func Providers() []*dnsaccountdata.ProviderView { // #nosec G101 -- 厂商元数据（字段名含 Token/Secret），无凭据值
	return []*dnsaccountdata.ProviderView{
		{
			Value: dnsaccountdata.ProviderAliyun, Label: dnsaccountdata.ProviderName(dnsaccountdata.ProviderAliyun),
			NeedAccessKey: true, NeedSecret: true,
			AccessKeyHint:      `AccessKey ID，如 LTAI5t****`,
			SecretHint:         `AccessKey Secret，仅用于 DNS 记录管理与 DNS-01 验证`,
			DocsURL:            `https://help.aliyun.com/zh/ram/user-guide/create-an-accesskey`,
			CertChannels:       dnsaccountdata.ProviderCertChannels(dnsaccountdata.ProviderAliyun),
			DefaultCertChannel: dnsaccountdata.DefaultCertChannel(dnsaccountdata.ProviderAliyun),
		},
		{
			Value: dnsaccountdata.ProviderDNSPod, Label: dnsaccountdata.ProviderName(dnsaccountdata.ProviderDNSPod),
			NeedAccessKey: true, NeedSecret: true,
			AccessKeyHint:      `腾讯云 SecretId（AKID 开头）或 DNSPod Token 的 ID`,
			SecretHint:         `腾讯云 SecretKey 或 DNSPod Token`,
			DocsURL:            `https://cloud.tencent.com/document/product/598/37140`,
			CertChannels:       dnsaccountdata.ProviderCertChannels(dnsaccountdata.ProviderDNSPod),
			DefaultCertChannel: dnsaccountdata.DefaultCertChannel(dnsaccountdata.ProviderDNSPod),
		},
		{
			Value: dnsaccountdata.ProviderCloudflare, Label: dnsaccountdata.ProviderName(dnsaccountdata.ProviderCloudflare),
			NeedToken:          true,
			TokenHint:          `API Token（需具备 Zone:DNS:Edit 权限），或 Global API Key`,
			DocsURL:            `https://developers.cloudflare.com/fundamentals/api/get-started/create-token/`,
			CertChannels:       dnsaccountdata.ProviderCertChannels(dnsaccountdata.ProviderCloudflare),
			DefaultCertChannel: dnsaccountdata.DefaultCertChannel(dnsaccountdata.ProviderCloudflare),
		},
		{
			Value: dnsaccountdata.ProviderHuaweiCloud, Label: dnsaccountdata.ProviderName(dnsaccountdata.ProviderHuaweiCloud),
			NeedAccessKey: true, NeedSecret: true, NeedRegion: true,
			AccessKeyHint:      `AK（访问密钥 ID）`,
			SecretHint:         `SK（访问密钥）`,
			RegionHint:         `如 cn-north-4，留空使用默认地区`,
			DocsURL:            `https://support.huaweicloud.com/devg-apisign/api-sign-provide-aksk.html`,
			CertChannels:       dnsaccountdata.ProviderCertChannels(dnsaccountdata.ProviderHuaweiCloud),
			DefaultCertChannel: dnsaccountdata.DefaultCertChannel(dnsaccountdata.ProviderHuaweiCloud),
		},
		{
			Value: dnsaccountdata.ProviderNamesilo, Label: dnsaccountdata.ProviderName(dnsaccountdata.ProviderNamesilo),
			NeedToken:          true,
			TokenHint:          `NameSilo API Key`,
			DocsURL:            `https://www.namesilo.com/api_reference.php`,
			CertChannels:       dnsaccountdata.ProviderCertChannels(dnsaccountdata.ProviderNamesilo),
			DefaultCertChannel: dnsaccountdata.DefaultCertChannel(dnsaccountdata.ProviderNamesilo),
		},
	}
}

// MaskTail 脱敏：保留前若干位，其余以 * 代替（长度不足时全掩码）
func MaskTail(value string, keep int) string {
	if strings.Compare(value, ``) == 0 {
		return ``
	}
	if keep <= 0 || len(value) <= keep {
		return strings.Repeat(`*`, 8)
	}
	return value[:keep] + strings.Repeat(`*`, 6)
}
