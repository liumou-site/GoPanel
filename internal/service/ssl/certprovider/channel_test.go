package certprovider

import (
	"errors"
	"strings"
	"testing"

	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"
	dnsaccountdata "cnb.cool/liumou178/GoPanel/internal/model/dnsaccount"
)

// 「选哪家厂商就走哪家的申请接口」这条硬规则的单元测试：
// 跨厂商组合必须被拒，官方 CA 与自定义网关对任何厂商账号都放行。

func account(name, provider, channel string) *dnsaccountdata.Account {
	return &dnsaccountdata.Account{Name: name, Provider: provider, CertProvider: channel}
}

func TestValidateChannelAllowsMatchingVendor(t *testing.T) {
	cases := []struct {
		name     string
		ca       string
		provided *dnsaccountdata.Account
	}{
		{`阿里云账号走阿里云 CAS`, certificatedata.AliyunCAS,
			account(`ali`, dnsaccountdata.ProviderAliyun, dnsaccountdata.CertProviderAliyun)},
		{`腾讯云账号走腾讯云 SSL`, certificatedata.TencentSSL,
			account(`tc`, dnsaccountdata.ProviderDNSPod, dnsaccountdata.CertProviderTencent)},
		{`华为云账号走华为云 CCM`, certificatedata.HuaweiCCM,
			account(`hw`, dnsaccountdata.ProviderHuaweiCloud, dnsaccountdata.CertProviderHuawei)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateChannel(tc.ca, tc.provided); err != nil {
				t.Fatalf(`同厂商组合不应被拒: %v`, err)
			}
		})
	}
}

func TestValidateChannelRejectsCrossVendor(t *testing.T) {
	// 阿里云账号 + 腾讯云证书接口：这是「用了别家云厂商的方式」，必须拒绝
	err := ValidateChannel(certificatedata.TencentSSL,
		account(`ali`, dnsaccountdata.ProviderAliyun, dnsaccountdata.CertProviderACME))
	if !errors.Is(err, ErrChannelMismatch) {
		t.Fatalf(`跨厂商组合应被拒: %v`, err)
	}

	// 厂商对得上但渠道没绑：同样拒绝（账号说自己是 ACME 通道，却选了厂商专属 CA）
	err = ValidateChannel(certificatedata.AliyunCAS,
		account(`ali`, dnsaccountdata.ProviderAliyun, dnsaccountdata.CertProviderACME))
	if !errors.Is(err, ErrChannelMismatch) {
		t.Fatalf(`渠道未绑定厂商 CA 应被拒: %v`, err)
	}

	// 绑了厂商渠道却选了官方 CA：也不允许（两者要一致）
	err = ValidateChannel(certificatedata.LetsEncrypt,
		account(`ali`, dnsaccountdata.ProviderAliyun, dnsaccountdata.CertProviderAliyun))
	if !errors.Is(err, ErrChannelMismatch) {
		t.Fatalf(`厂商渠道 + 官方 CA 应被拒: %v`, err)
	}
}

func TestValidateChannelAllowsOfficialCAForAnyVendor(t *testing.T) {
	// 官方 CA 走标准 ACME 协议：任何厂商的账号都能提供 DNS-01 凭据
	official := []string{certificatedata.LetsEncrypt, certificatedata.ZeroSSL,
		certificatedata.Google, certificatedata.Custom}
	providers := []string{dnsaccountdata.ProviderAliyun, dnsaccountdata.ProviderDNSPod,
		dnsaccountdata.ProviderCloudflare, dnsaccountdata.ProviderHuaweiCloud,
		dnsaccountdata.ProviderNamesilo}
	for _, ca := range official {
		for _, provider := range providers {
			acc := account(`acc`, provider, dnsaccountdata.CertProviderACME)
			if err := ValidateChannel(ca, acc); err != nil {
				t.Fatalf(`官方 CA %s + %s 账号不应被拒: %v`, ca, provider, err)
			}
		}
	}
}

func TestValidateChannelAllowsCustomACMEChannel(t *testing.T) {
	// 账号绑定「自定义 ACME 网关」仍走标准 ACME 协议，官方/自定义 CA 都应放行。
	official := []string{certificatedata.LetsEncrypt, certificatedata.Custom}
	for _, ca := range official {
		acc := account(`custom-acc`, dnsaccountdata.ProviderAliyun, dnsaccountdata.CertProviderCustom)
		if err := ValidateChannel(ca, acc); err != nil {
			t.Fatalf(`自定义 ACME 渠道账号使用 %s 不应被拒: %v`, ca, err)
		}
	}
}

func TestProviderCertChannel(t *testing.T) {
	if strings.Compare(ProviderCertChannel(dnsaccountdata.ProviderCloudflare), ``) != 0 {
		t.Fatal(`Cloudflare 没有自有 CA，不应映射到云厂商证书通道`)
	}
	if strings.Compare(ProviderCertChannel(dnsaccountdata.ProviderNamesilo), ``) != 0 {
		t.Fatal(`NameSilo 没有自有 CA，不应映射到云厂商证书通道`)
	}
	if !SupportedProvider(dnsaccountdata.ProviderAliyun) {
		t.Fatal(`阿里云应支持自有证书服务通道`)
	}
}
