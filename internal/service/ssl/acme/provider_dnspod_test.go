package acme

import (
	"testing"
)

// DNSPod 双通道：腾讯云 AK/SK（官方 SDK）与经典 Token 的分流判定。

func TestIsTencentCloudCredential(t *testing.T) {
	cases := map[string]bool{
		`AKIDnQtMrNsP6oaRQJ1kQ2bH0iFl9L`: true,  // 腾讯云 SecretId
		` AKIDxxx `:                      true,  // 首尾空白可容忍
		`12345`:                          false, // DNSPod 经典 Token ID
		``:                               false,
	}
	for ak, want := range cases {
		if got := isTencentCloudCredential(&Credentials{Provider: `dnspod`, AccessKey: ak}); got != want {
			t.Fatalf("AKID 判定错误: %q → %v", ak, got)
		}
	}
}

func TestDnspodProviderRouting(t *testing.T) {
	tc, err := (&dnspodProvider{cred: &Credentials{
		Provider: `dnspod`, AccessKey: `AKIDtest`, AccessSecret: `secret`,
	}}).tencent()
	if err != nil {
		t.Fatalf("腾讯云凭据应构建 SDK 适配器: %v", err)
	}
	if tc == nil || tc.client == nil {
		t.Fatal("AKID 凭据应返回 SDK 客户端")
	}

	tc, err = (&dnspodProvider{cred: &Credentials{
		Provider: `dnspod`, AccessKey: `12345`, AccessSecret: `token`,
	}}).tencent()
	if err != nil {
		t.Fatalf("经典 Token 不应报错: %v", err)
	}
	if tc != nil {
		t.Fatal("经典 Token 不应走腾讯云 SDK 通道")
	}
}
