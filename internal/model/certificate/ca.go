// ca.go 证书签发通道（CA）的枚举、厂商配对规则与候选过滤。
//
// 为什么单独成文件：CA 不只是一串目录地址 —— 它决定**签发请求发给谁**，
// 因此还要承载「这条通道只能用哪家账号」的约束（见 CAsForProvider / CAProvider），
// 服务层的入参校验与前端下拉的候选过滤都读同一张表。
package certificate

import "strings"

// CA 标识（托管证书的签发通道）。
//
// 分两类，前端下拉按这一类值分档展示：
//   - **官方 CA / 网关**：走 ACME 标准协议，任意厂商的 DNS 账号都能作为
//     DNS-01 验证凭据（面板不绑定厂商）；
//   - **云厂商证书服务**：走所选厂商自家的证书签发接口，只能用该厂商的账号，
//     由厂商后端完成域名验证与签发（详见 service/ssl/certprovider）。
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
	// AliyunCAS 阿里云数字证书服务（云厂商自研接口）
	AliyunCAS = `aliyun_cas`
	// TencentSSL 腾讯云 SSL 证书服务（云厂商自研接口）
	TencentSSL = `tencent_ssl`
	// HuaweiCCM 华为云 SSL 证书服务（云厂商自研接口）
	HuaweiCCM = `huawei_ccm`
)

// ProviderChannelCA 厂商专属证书通道 → CA 标识的映射。
//
// DNS 账号的「证书渠道」字段用这里的键（与 dnsaccount 的 CertProvider* 常量同值），
// 值即证书上的 CA 标识；两侧共用一张表，避免「账号说自己是阿里云通道、
// 证书却写着别家 CA」这种对不上的状态。
var ProviderChannelCA = map[string]string{
	`aliyun_cas`:      AliyunCAS,
	`tencent_ssl`:     TencentSSL,
	`huawei_ccm`:      HuaweiCCM,
	`volcengine_cert`: VortecengineCA,
}

// VortecengineCA 火山引擎证书中心（暂未开放签发，仅保留标识占位）
const VortecengineCA = `volcengine_cert`

// CAForProviderChannel 厂商专属证书渠道对应的 CA 标识（无则返回空串）
func CAForProviderChannel(provider string) string {
	return ProviderChannelCA[strings.TrimSpace(provider)]
}

// CAManagedByProvider CA 是否走云厂商自有签发接口（而非 ACME 标准协议）
func CAManagedByProvider(ca string) bool {
	for _, mapped := range ProviderChannelCA {
		if strings.EqualFold(mapped, strings.TrimSpace(ca)) {
			return true
		}
	}
	return false
}

// CAs 内置 CA 列表（顺序即前端下拉展示顺序）
//
// 说明：本列表只提供「目录地址」维度的内置常量，实际签发请求由服务层发起。
// 若面板所在网络无法直连境外 CA（Let's Encrypt 等），可在证书上把 CA 选为
// custom 并填写国内厂商或自建 ACME 网关的目录地址，全程走该网关完成签发。
// CA 服务端元信息。
type CA struct {
	Value    string `json:"value"`    // 档位
	Label    string `json:"label"`    // 展示名
	Endpoint string `json:"endpoint"` // CA目录地址（ACME 标准协议通道使用）
	Desc     string `json:"desc"`     // 描述
	// Provider 云厂商专属 CA 必须使用的账号厂商（空 = 官方 CA，走 ACME 标准协议）
	Provider string `json:"provider"` // 必须使用的 DNS 账号厂商
}

var CAs = []*CA{
	{Value: LetsEncrypt, Label: `Let's Encrypt`, Endpoint: `https://acme-v02.api.letsencrypt.org/directory`, Desc: `免费证书，需服务器可访问 CA 目录`},
	{Value: LetsEncryptStaging, Label: `Let's Encrypt Staging`, Endpoint: `https://acme-staging-v02.api.letsencrypt.org/directory`, Desc: `测试环境，无速率限制，签出的证书不受信任`},
	{Value: ZeroSSL, Label: `ZeroSSL`, Endpoint: `https://acme.zerossl.com/v2/DV90`, Desc: `免费 DV 证书`},
	{Value: Google, Label: `Google Trust Services`, Endpoint: `https://dv.acme-v02.api.pki.goog/directory`, Desc: `免费 DV 证书`},
	{Value: Custom, Label: `自定义 ACME 目录`, Endpoint: ``, Desc: `填写自建/代理 ACME 服务的目录地址，避免直连境外 CA`},
	{Value: AliyunCAS, Label: `阿里云数字证书服务`, Provider: AliyunCAS, Desc: `调用阿里云自有证书接口签发，只能配阿里云账号，国内网络下最稳`},
	{Value: TencentSSL, Label: `腾讯云 SSL 证书服务`, Provider: TencentSSL, Desc: `调用腾讯云自有证书接口签发，只能配腾讯云（DNSPod）账号`},
	{Value: HuaweiCCM, Label: `华为云 SSL 证书服务`, Provider: HuaweiCCM, Desc: `调用华为云自有证书接口签发，只能配华为云账号`},
}

// CAEndpoint 返回 CA 标识对应的 ACME 目录地址（未命中返回空串）
func CAEndpoint(ca string) string {
	ca = strings.TrimSpace(ca)
	for _, item := range CAs {
		if strings.EqualFold(item.Value, ca) {
			return item.Endpoint
		}
	}
	return ``
}

// CAName CA 展示名（未知值回退原值）
func CAName(ca string) string {
	ca = strings.TrimSpace(ca)
	for _, item := range CAs {
		if strings.EqualFold(item.Value, ca) {
			return item.Label
		}
	}
	return ca
}

// ValidCA 校验 CA 标识
func ValidCA(ca string) bool {
	return strings.Compare(CAEndpoint(ca), ``) != 0 || strings.EqualFold(ca, Custom) || CAManagedByProvider(ca)
}

// CAProvider 该 CA 是否要求特定厂商的 DNS 账号（空 = 任意厂商账号均可）
func CAProvider(ca string) string {
	ca = strings.TrimSpace(ca)
	for _, item := range CAs {
		if strings.EqualFold(item.Value, ca) {
			return item.Provider
		}
	}
	return ``
}

// CAsForProvider 按 DNS 账号的厂商过滤可选 CA。
//
// 规则（用户要求：不能使用其他云厂商的方式，但可以用证书官方机构的官方接口）：
//   - 账号属于某云厂商 → 只给该厂商的自有 CA + 官方 CA / 自定义网关；
//     其它云厂商的 CA 一律不出现在候选里，前端也就不会选到。
//   - 账号所属厂商没有自有证书服务（Cloudflare / NameSilo）→ 只给官方 CA 通道。
func CAsForProvider(provider string) []*CA {
	provider = strings.TrimSpace(provider)
	out := make([]*CA, 0, len(CAs))
	for _, item := range CAs {
		if strings.Compare(item.Provider, ``) == 0 {
			out = append(out, item)
			continue
		}
		if strings.EqualFold(item.Provider, ProviderChannelCA[providerChannelOf(provider)]) {
			out = append(out, item)
		}
	}
	return out
}

// providerChannelOf 厂商 → 其自有证书渠道标识（无则空串）
func providerChannelOf(provider string) string {
	switch provider {
	case `alidns`:
		return `aliyun_cas`
	case `dnspod`:
		return `tencent_ssl`
	case `huaweicloud`:
		return `huawei_ccm`
	default:
		return ``
	}
}
