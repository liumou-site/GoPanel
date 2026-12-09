// store.go 入参规范化、模型构建与凭据加解密。
package dnsaccount

import (
	"strings"

	dnsaccountdata "cnb.cool/liumou178/GoPanel/internal/model/dnsaccount"

	"cnb.cool/liumou178/GoPanel/internal/secret"
)

// normalizeInput 清洗入参
func normalizeInput(in *Input) {
	in.Name = strings.TrimSpace(in.Name)
	in.Provider = strings.ToLower(strings.TrimSpace(in.Provider))
	in.AccessKey = strings.TrimSpace(in.AccessKey)
	in.AccessSecret = strings.TrimSpace(in.AccessSecret)
	in.APIToken = strings.TrimSpace(in.APIToken)
	in.Region = strings.TrimSpace(in.Region)
	in.Remark = strings.TrimSpace(in.Remark)
	in.CertProvider = strings.ToLower(strings.TrimSpace(in.CertProvider))
	in.CertEndpoint = strings.TrimSpace(in.CertEndpoint)
	// 证书渠道按厂商收敛：没填就按厂商给默认值（有自有证书服务的厂商默认走自家接口）；
	// 填了但不属于该厂商可选集合的，一律落回通用通道，避免出现
	// 「阿里云账号绑着腾讯云证书渠道」这种注定签不出来的组合。
	if strings.Compare(in.CertProvider, ``) == 0 || !dnsaccountdata.CertChannelAllowed(in.Provider, in.CertProvider) {
		in.CertProvider = dnsaccountdata.DefaultCertChannel(in.Provider)
	}
	if strings.Compare(in.Enabled, `on`) != 0 && strings.Compare(in.Enabled, `off`) != 0 {
		in.Enabled = `on`
	}
}

// ensureCredential 校验厂商必填凭据（新增时必填；编辑时留空表示沿用原值）
func ensureCredential(in *Input, old *dnsaccountdata.Account) error {
	switch in.Provider {
	case dnsaccountdata.ProviderCloudflare, dnsaccountdata.ProviderNamesilo:
		if strings.Compare(in.APIToken, ``) == 0 && (old == nil || strings.Compare(old.APIToken, ``) == 0) {
			return ErrCredentialMissing
		}
	default:
		if strings.Compare(in.AccessKey, ``) == 0 && (old == nil || strings.Compare(old.AccessKey, ``) == 0) {
			return ErrCredentialMissing
		}
		if strings.Compare(in.AccessSecret, ``) == 0 && (old == nil || strings.Compare(old.AccessSecret, ``) == 0) {
			return ErrCredentialMissing
		}
	}
	return nil
}

// buildModel 由入参构建模型。
//
//   - old 为 nil 表示新增；
//   - 编辑时凭据留空沿用旧密文（实现「不改凭据即可保存其他字段」）；
//   - 凭据非空且与旧密文不同时重新加密，避免双重加密。
func buildModel(in *Input, old *dnsaccountdata.Account) (*dnsaccountdata.Account, error) {
	m := &dnsaccountdata.Account{
		Name:         in.Name,
		Provider:     in.Provider,
		AccessKey:    in.AccessKey,
		Region:       in.Region,
		Remark:       in.Remark,
		Enabled:      in.Enabled,
		CertProvider: in.CertProvider,
		CertEndpoint: in.CertEndpoint,
	}
	if old != nil {
		m.Created = old.Created
		if strings.Compare(m.AccessKey, ``) == 0 {
			m.AccessKey = old.AccessKey
		}
	}
	var err error
	if m.AccessSecret, err = encryptOrKeep(in.AccessSecret, old, func(o *dnsaccountdata.Account) string {
		return o.AccessSecret
	}); err != nil {
		return nil, err
	}
	if m.APIToken, err = encryptOrKeep(in.APIToken, old, func(o *dnsaccountdata.Account) string {
		return o.APIToken
	}); err != nil {
		return nil, err
	}
	return m, nil
}

// encryptOrKeep 值未变化（等于旧密文）时保持原样，否则加密
func encryptOrKeep(value string, old *dnsaccountdata.Account, pick func(*dnsaccountdata.Account) string) (string, error) {
	if strings.Compare(value, ``) == 0 {
		if old != nil {
			return pick(old), nil
		}
		return ``, nil
	}
	if old != nil && strings.Compare(value, pick(old)) == 0 {
		return value, nil
	}
	return secret.Encrypt(value, secret.ContextDNSAccountCredential)
}

// Credentials 解密后的账号凭据（供 ACME / DDNS 等下游使用）
type Credentials struct {
	Provider     string // DNS 厂商标识
	AccessKey    string // 访问密钥 ID
	AccessSecret string // 访问密钥 Secret（明文，仅内存使用）
	APIToken     string // API Token（明文，仅内存使用）
	Region       string // 地域
}

// Resolve 取指定账号的解密凭据（凭据用于下游调用，调用方禁止打印明文）
func (s *Service) Resolve(uuid string) (*Credentials, error) {
	m, err := s.load(uuid)
	if err != nil {
		return nil, err
	}
	if strings.Compare(m.Enabled, `on`) != 0 {
		return nil, ErrInvalidInput
	}
	accessSecret, err := secret.Decrypt(m.AccessSecret, secret.ContextDNSAccountCredential)
	if err != nil {
		return nil, err
	}
	token, err := secret.Decrypt(m.APIToken, secret.ContextDNSAccountCredential)
	if err != nil {
		return nil, err
	}
	return &Credentials{
		Provider:     m.Provider,
		AccessKey:    m.AccessKey,
		AccessSecret: accessSecret,
		APIToken:     token,
		Region:       m.Region,
	}, nil
}
