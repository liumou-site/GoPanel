// Responses.go 云平台 DNS 账号域的读操作响应体（出参）。
package dnsaccount

// ProviderView DNS 厂商元信息（前端表单按厂商渲染不同字段）。
type ProviderView struct {
	Value         string `json:"value"`           // 档位
	Label         string `json:"label"`           // 展示名
	NeedAccessKey bool   `json:"need_access_key"` // 需要AccessKey
	NeedSecret    bool   `json:"need_secret"`     // 需要Secret
	NeedToken     bool   `json:"need_token"`      // 需要Token
	NeedRegion    bool   `json:"need_region"`     // 需要地域
	AccessKeyHint string `json:"access_key_hint"` // AccessKey提示
	SecretHint    string `json:"secret_hint"`     // Secret提示
	TokenHint     string `json:"token_hint"`      // Token提示
	RegionHint    string `json:"region_hint"`     // 地域提示
	DocsURL       string `json:"docs_url"`        // 官方接入说明页（如何获取凭据），空表示无
	// CertChannels 该厂商可绑定的证书渠道（自有证书服务在前，ACME 兜底）
	CertChannels []string `json:"cert_channels"` // 可绑定的证书渠道
	// DefaultCertChannel 默认证书渠道：有自有证书服务的厂商默认走自家接口
	DefaultCertChannel string `json:"default_cert_channel"` // 默认证书渠道
}

// ProvidersResult DNS 服务商列表响应（GET /dnsaccount/providers）。
type ProvidersResult struct {
	List          []*ProviderView     `json:"list"`           // 列表
	Total         int                 `json:"total"`          // 总计
	CertProviders []*CertProviderItem `json:"cert_providers"` // 证书平台列表
}
