package dnsaccount

import (
	"strings"
	"testing"
)

func TestDefaultCertChannel(t *testing.T) {
	cases := []struct {
		provider string
		want     string
	}{
		{ProviderAliyun, CertProviderAliyun},
		{ProviderDNSPod, CertProviderTencent},
		{ProviderHuaweiCloud, CertProviderHuawei},
		{"unknown", CertProviderACME},
		{"", CertProviderACME},
	}
	for _, tc := range cases {
		if got := DefaultCertChannel(tc.provider); strings.Compare(got, tc.want) != 0 {
			t.Errorf("DefaultCertChannel(%q) = %q，期望 %q", tc.provider, got, tc.want)
		}
	}
}

func TestCertChannelAllowed(t *testing.T) {
	// 默认渠道必须在其厂商的允许清单里（这是两个函数之间的真实不变量）
	for _, provider := range []string{ProviderAliyun, ProviderDNSPod, ProviderHuaweiCloud, "unknown", ""} {
		if !CertChannelAllowed(provider, DefaultCertChannel(provider)) {
			t.Errorf("厂商 %q 的默认渠道 %q 不在允许清单内", provider, DefaultCertChannel(provider))
		}
	}
	if CertChannelAllowed(ProviderAliyun, "not-a-channel") {
		t.Error("不存在的渠道不应被允许")
	}
}

func TestValidCertProvider(t *testing.T) {
	for _, item := range CertProviders {
		if !ValidCertProvider(item.Value) {
			t.Errorf("ValidCertProvider(%q) 应为 true（来自清单）", item.Value)
		}
	}
	if ValidCertProvider("not-a-provider") {
		t.Error("未知厂商应为 false")
	}
}

func TestAccountApplyDefaults(t *testing.T) {
	m := &Account{}
	m.ApplyDefaults()
	if strings.Compare(m.Enabled, "on") != 0 || strings.Compare(m.CertProvider, CertProviderACME) != 0 || strings.Compare(m.ConnStatus, "unknown") != 0 {
		t.Fatalf("Account.ApplyDefaults() = %+v", m)
	}
	custom := &Account{Enabled: "off", CertProvider: ProviderAliyun, ConnStatus: "ok"}
	custom.ApplyDefaults()
	if strings.Compare(custom.Enabled, "off") != 0 || strings.Compare(custom.CertProvider, ProviderAliyun) != 0 || strings.Compare(custom.ConnStatus, "ok") != 0 {
		t.Fatalf("已有值被覆盖：%+v", custom)
	}
}
