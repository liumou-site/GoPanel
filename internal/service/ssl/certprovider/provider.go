// Package certprovider 云平台自研证书服务适配层。
//
// 为什么要有这一层（与 acme 包的区别）：
//   - ACME（acme 包）是**标准协议**通道：客户端直连 CA 目录完成 DNS-01 验证，
//     只要网络能到 CA 即可签发。选它时面板不绑定任何厂商，CN 之外的
//     Let's Encrypt / ZeroSSL / Google 等官方 CA 都走这条通道；
//   - 本包是**云厂商原生接口**通道：直接调用所选厂商自家的证书服务 API
//     （阿里云 CAS / 腾讯云 SSL / 华为云 CCM / 火山引擎证书中心），
//     由厂商后端代为完成域名验证与签发。
//
// 相对直连 CA，走厂商自有接口的价值在于「一次配置、网络链路确定」：
//   - 面板所在网络未必能直连境外 CA（超时、TLS 拦截、DNS 污染），
//     而云厂商的 OpenAPI 端点在国内网络下始终可达，签发异常概率大幅下降；
//   - 域名已托管在同一家云厂商时，厂商侧可自动完成 DNS 校验，无需面板写 TXT；
//   - 复用面板已托管的厂商凭据（同一份 AK/SK），不新增凭据面。
//
// 一条硬规则：**厂商通道只能调该厂商自己的证书接口**。
// 选阿里云账号就走阿里云 CAS，绝不回退到 ACME 或别家云 —— 跨厂商调用会因为
// 域名不在该厂商账号下而失败，与其「兜底」出一个看不懂的错误，不如前置拒绝。
package certprovider

import (
	"context"
	"errors"
	"fmt"
	"strings"

	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"
	dnsaccountdata "cnb.cool/liumou178/GoPanel/internal/model/dnsaccount"

	"cnb.cool/liumou178/GoPanel/internal/service/dnsaccount"
)

// 业务错误哨兵
var (
	// ErrUnsupported 该厂商没有对应的证书服务通道（如 Cloudflare / NameSilo，
	// 它们只是 DNS 服务商，没有自有 CA）
	ErrUnsupported = errors.New(`该厂商不提供证书签发接口`)
	// ErrChannelMismatch 账号绑定的渠道与所选 CA 不匹配（厂商 ↔ 厂商专属 CA）
	ErrChannelMismatch = errors.New(`账号的证书渠道与所选 CA 不匹配`)
	// ErrNeedDomain 云厂商通道必须携带域名（不支持 IP）
	ErrNeedDomain = errors.New(`云厂商证书服务仅支持域名，不支持 IP 地址`)
)

// Credentials 厂商凭据（由 dnsaccount 服务解密后传入，调用方禁止打印明文）
type Credentials struct {
	Provider     string // DNS/云厂商标识（alidns / dnspod / huaweicloud …）
	AccessKey    string // 访问密钥 ID
	AccessSecret string // 访问密钥 Secret
	APIToken     string // API Token（部分厂商以 Token 代替 AK/SK）
	Region       string // 地域（华为云需显式指定）
}

// IssueRequest 云厂商证书签发请求
type IssueRequest struct {
	Domains []string // 覆盖域名（不含通配符以外的修饰，通配符由厂商决定是否支持）
	Email   string   // 联系邮箱（部分厂商接口要求，缺失时面板补默认值）
	// Progress 分阶段进度回调（可选）：由后台任务写入任务日志，
	// 前端据此展示「签发到了哪一步」
	Progress func(message string)
}

// report 安全地报告一次阶段进度
func (req *IssueRequest) report(format string, args ...any) {
	if req == nil || req.Progress == nil {
		return
	}
	req.Progress(fmt.Sprintf(format, args...))
}

// IssueResult 云厂商证书签发结果
type IssueResult struct {
	CertPEM  string // 证书链 PEM（leaf 在前）
	KeyPEM   string // 证书私钥 PEM（厂商回传的明文私钥，落盘时 0600）
	Issuer   string // 签发者（CN）
	Serial   string // 序列号（十六进制）
	NotAfter int64  // 到期时间（Unix 秒，0 表示厂商未返回）
}

// Signer 云厂商证书服务适配接口
type Signer interface {
	// Name 厂商展示名（用于任务日志）
	Name() string
	// Apply 提交签发申请，返回厂商侧订单号
	Apply(ctx context.Context, req *IssueRequest) (string, error)
	// Wait 轮询订单直到签发完成或失败
	Wait(ctx context.Context, orderID string, req *IssueRequest) (*IssueResult, error)
}

// SupportedProvider 该厂商是否有原生证书服务通道
//
// Cloudflare / NameSilo 只做 DNS 解析、没有自有 CA，返回 false —— 这类账号
// 只能走 ACME 标准协议通道（网关注册商除外，见域名侧 CA 列表）。
func SupportedProvider(provider string) bool {
	return strings.Compare(ProviderCertChannel(provider), ``) != 0
}

// ProviderCertChannel 厂商对应的专属证书渠道标识（无则返回空串）。
//
// 渠道标识与证书上的 CA 标识同值（如 aliyun_cas）—— 一张表管两侧，
// 账号渠道和证书 CA 天然对得上。
func ProviderCertChannel(provider string) string {
	switch strings.TrimSpace(provider) {
	case dnsaccountdata.ProviderAliyun:
		return certificatedata.AliyunCAS
	case dnsaccountdata.ProviderDNSPod:
		return certificatedata.TencentSSL
	case dnsaccountdata.ProviderHuaweiCloud:
		return certificatedata.HuaweiCCM
	default:
		return ``
	}
}

// ValidateChannel 校验「账号绑定的渠道」与「证书所选 CA」的组合是否合法。
//
// 规则（用户的硬要求）：
//  1. 云厂商专属 CA 只能配同厂商的账号 —— 选阿里云的证书接口就必须用阿里云账号；
//  2. 账号绑定了某厂商专属渠道（如 aliyun_cas），证书上的 CA 也必须是它；
//  3. 官方 CA（Let's Encrypt / ZeroSSL / Google）与自定义 ACME 网关走标准协议，
//     任何厂商的账号都能用（它只是 DNS-01 验证凭据的提供方）。
func ValidateChannel(ca string, account *dnsaccountdata.Account) error {
	if account == nil {
		return nil
	}
	bound := strings.TrimSpace(account.CertProvider)
	if strings.Compare(bound, ``) == 0 {
		bound = dnsaccountdata.CertProviderACME
	}
	owner, ok := requiredProviderForCA(ca)
	if !ok {
		// 官方 CA / 自定义网关：只要求账号别绑着厂商专属渠道。
		// 自定义 ACME 网关账号（custom_acme）同样属于标准协议通道，不能被误判。
		if !isStandardACMEChannel(bound) {
			return fmt.Errorf(`%w：CA %s 走标准 ACME 协议，而账号「%s」绑定了 %s。`+
				`请把账号的证书渠道改为 ACME 标准协议，或把证书 CA 改为该厂商的证书服务`,
				ErrChannelMismatch, ca, account.Name, dnsaccountdata.CertProviderName(bound))
		}
		return nil
	}
	if !strings.EqualFold(account.Provider, owner) {
		return fmt.Errorf(`%w：CA %s 只接受%s账号，当前账号「%s」是%s。`+
			`云厂商证书接口由各家自建，跨厂商调用必然失败，请改选与账号匹配的 CA`,
			ErrChannelMismatch, ca, dnsaccountdata.ProviderName(owner),
			account.Name, dnsaccountdata.ProviderName(account.Provider))
	}
	if !strings.EqualFold(bound, ca) {
		return fmt.Errorf(`%w：账号「%s」的证书渠道是 %s，而证书 CA 是 %s。`+
			`请把账号的证书渠道改为「%s」，或把证书 CA 改为「%s」`,
			ErrChannelMismatch, account.Name, dnsaccountdata.CertProviderName(bound), ca,
			dnsaccountdata.CertProviderName(ca), dnsaccountdata.CertProviderName(bound))
	}
	return nil
}

// isStandardACMEChannel 账号证书渠道是否为标准 ACME（官方 CA / 自定义网关）。
func isStandardACMEChannel(channel string) bool {
	return strings.EqualFold(channel, dnsaccountdata.CertProviderACME) ||
		strings.EqualFold(channel, dnsaccountdata.CertProviderCustom)
}

// providerCAOwners 厂商专属 CA → 该 CA 只接受哪家账号。
//
// 这张表是「不许串台」的落点：CA 与厂商一一对应，配对失败就直接拒绝。
var providerCAOwners = map[string]string{
	certificatedata.AliyunCAS:  dnsaccountdata.ProviderAliyun,
	certificatedata.TencentSSL: dnsaccountdata.ProviderDNSPod,
	certificatedata.HuaweiCCM:  dnsaccountdata.ProviderHuaweiCloud,
}

// requiredProviderForCA 该 CA 是否要求特定厂商账号
func requiredProviderForCA(ca string) (string, bool) {
	provider, ok := providerCAOwners[strings.TrimSpace(ca)]
	return provider, ok
}

// NewSigner 按渠道构建云厂商证书服务适配器。
//
// 只按**账号绑定的渠道**分发：不会出现「选阿里云却调腾讯云」「厂商失败就回退
// ACME」这类跨通道行为。
func NewSigner(cred *dnsaccount.Credentials) (Signer, error) {
	if cred == nil {
		return nil, ErrUnsupported
	}
	switch ProviderCertChannel(cred.Provider) {
	case dnsaccountdata.CertProviderAliyun:
		return newAliyunCAS(&Credentials{
			Provider: cred.Provider, AccessKey: cred.AccessKey,
			AccessSecret: cred.AccessSecret, Region: cred.Region,
		})
	case dnsaccountdata.CertProviderTencent:
		return newTencentSSL(&Credentials{
			Provider: cred.Provider, AccessKey: cred.AccessKey,
			AccessSecret: cred.AccessSecret, Region: cred.Region,
		})
	case dnsaccountdata.CertProviderHuawei:
		return newHuaweiCCM(&Credentials{
			Provider: cred.Provider, AccessKey: cred.AccessKey,
			AccessSecret: cred.AccessSecret, Region: cred.Region,
		})
	default:
		return nil, fmt.Errorf(`%w: %s`, ErrUnsupported,
			dnsaccountdata.ProviderName(cred.Provider))
	}
}

// contactEmail 厂商接口要求联系邮箱，缺失时用面板默认值占位
func contactEmail(raw string) string {
	if email := strings.TrimSpace(raw); strings.Compare(email, ``) != 0 {
		return email
	}
	return defaultContactEmail
}

// defaultContactEmail 缺省联系邮箱（仅用于满足厂商接口必填，不用于接收邮件）
const defaultContactEmail = `admin@gopanel.local`

// DomainList 归一化域名列表（去空、去重、去通配符前缀）
func DomainList(domains []string) []string {
	seen := make(map[string]bool, len(domains))
	out := make([]string, 0, len(domains))
	for _, domain := range domains {
		d := strings.ToLower(strings.TrimSpace(domain))
		d = strings.TrimPrefix(d, `*.`)
		if strings.Compare(d, ``) == 0 || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	return out
}
