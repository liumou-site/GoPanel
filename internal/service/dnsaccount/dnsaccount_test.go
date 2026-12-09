package dnsaccount

import (
	"strings"
	"testing"

	dnsaccountdata "cnb.cool/liumou178/GoPanel/internal/model/dnsaccount"

	"cnb.cool/liumou178/GoPanel/internal/secret"
)

// DNS 账号：入参规范化、凭据加密落库与编辑保留（BuildModelForTest 测试钩子）。

func TestBuildModelForTestNew(t *testing.T) {
	in := &Input{Name: "阿里云", Provider: "alidns", AccessKey: "ak-1", AccessSecret: "secret-1"}
	m, err := BuildModelForTest(in, nil)
	if err != nil {
		t.Fatalf("构建失败: %v", err)
	}
	if strings.Compare(m.Name, "阿里云") != 0 || strings.Compare(m.Provider, "alidns") != 0 {
		t.Fatalf("基础字段错误: %+v", m)
	}
	if strings.Compare(m.AccessSecret, "secret-1") == 0 {
		t.Fatal("落库密钥不应为明文")
	}
}

func TestBuildModelForTestEditKeepsBlank(t *testing.T) {
	old := &dnsaccountdata.Account{Name: "旧账号", Provider: "alidns", AccessKey: "old-ak", AccessSecret: "cipher-old"}
	in := &Input{Name: "新账号", Provider: "alidns", AccessKey: "new-ak"} // 密钥留空
	m, err := BuildModelForTest(in, old)
	if err != nil {
		t.Fatalf("构建失败: %v", err)
	}
	if strings.Compare(m.AccessSecret, "cipher-old") != 0 {
		t.Fatal("编辑时密钥留空应沿用旧密文")
	}
	if strings.Compare(m.Name, "新账号") != 0 {
		t.Fatalf("名称应更新: %q", m.Name)
	}
}

func TestProviders(t *testing.T) {
	providers := Providers()
	if len(providers) == 0 {
		t.Fatal("供应商列表不应为空")
	}
	found := false
	for _, p := range providers {
		if strings.Compare(p.Value, "alidns") == 0 {
			found = true
		}
	}
	if !found {
		t.Fatal("供应商列表应包含 alidns")
	}
}

// 凭据统一由 internal/secret 加密（AES-256-GCM，enc:v2:<keyid> 格式）：
// 断言密文版本、可解密回原文，以及密钥域与其它用途保持隔离。
func TestBuildModelForTestUsesUnifiedCodec(t *testing.T) {
	in := &Input{
		Name:         "cloudflare",
		Provider:     dnsaccountdata.ProviderCloudflare,
		APIToken:     "cf-token-1",
		AccessSecret: "cf-secret-1",
	}
	m, err := BuildModelForTest(in, nil)
	if err != nil {
		t.Fatalf("构建失败: %v", err)
	}
	for name, stored := range map[string]string{"api_token": m.APIToken, "access_secret": m.AccessSecret} {
		if !strings.HasPrefix(stored, `enc:v2:`) {
			t.Fatalf("%s 应为 enc:v2: 密文: %q", name, stored)
		}
	}
	got, err := secret.Decrypt(m.APIToken, secret.ContextDNSAccountCredential)
	if err != nil || strings.Compare(got, "cf-token-1") != 0 {
		t.Fatalf("凭据应可解密回原文: %q %v", got, err)
	}
	// 域分离：DNS 凭据不能被堡垒机用途解开
	if _, err := secret.Decrypt(m.APIToken, secret.ContextBastionCredential); err == nil {
		t.Fatal("DNS 凭据不应被其它用途解密")
	}
}
