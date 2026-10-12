// store.go 入参规范化、模型构建与凭据加解密。
package dnsaccount

import (
	"strings"

	dnsaccountdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/dnsaccount"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/secret"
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
	if in.CertProvider == `` || !dnsaccountdata.CertChannelAllowed(in.Provider, in.CertProvider) {
		in.CertProvider = dnsaccountdata.DefaultCertChannel(in.Provider)
	}
	if in.Enabled != `on` && in.Enabled != `off` {
		in.Enabled = `on`
	}
}

// ensureCredential 校验厂商必填凭据（新增时必填；编辑时留空表示沿用原值）
func ensureCredential(in *Input, old *dnsaccountdata.Account) error {
	switch in.Provider {
	case dnsaccountdata.ProviderCloudflare, dnsaccountdata.ProviderNamesilo:
		if in.APIToken == `` && (old == nil || old.APIToken == ``) {
			return ErrCredentialMissing
		}
	default:
		if in.AccessKey == `` && (old == nil || old.AccessKey == ``) {
			return ErrCredentialMissing
		}
		if in.AccessSecret == `` && (old == nil || old.AccessSecret == ``) {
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
		if m.AccessKey == `` {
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
	if value == `` {
		if old != nil {
			return pick(old), nil
		}
		return ``, nil
	}
	if old != nil && value == pick(old) {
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
	if m.Enabled != `on` {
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
