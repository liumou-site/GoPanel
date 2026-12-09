package dnsaccount

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// DNS 账号「测试连接」：凭据归并与注入式校验（纯逻辑，不发起网络请求）。

func TestResolveTestCredentialsFromForm(t *testing.T) {
	s := NewService()
	cred, err := s.resolveTestCredentials(&TestInput{
		Provider: " Cloudflare ",
		APIToken: "tok-1",
	})
	if err != nil {
		t.Fatalf("表单凭据应可直接解析: %v", err)
	}
	if strings.Compare(cred.Provider, "cloudflare") != 0 || strings.Compare(cred.APIToken, "tok-1") != 0 {
		t.Fatalf("凭据归并错误: %+v", cred)
	}
}

func TestResolveTestCredentialsMissing(t *testing.T) {
	s := NewService()
	if _, err := s.resolveTestCredentials(&TestInput{Provider: "alidns"}); !errors.Is(err, ErrCredentialMissing) {
		t.Fatalf("缺少凭据应报 ErrCredentialMissing: %v", err)
	}
	if _, err := s.resolveTestCredentials(&TestInput{Provider: "unknown", APIToken: "t"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("未知厂商应报 ErrInvalidInput: %v", err)
	}
}

func TestServiceTestWithStubVerifier(t *testing.T) {
	s := NewService()
	RegisterCredentialVerifier(func(ctx context.Context, cred *Credentials) error {
		if strings.Compare(cred.Provider, "cloudflare") != 0 {
			t.Fatalf("应收到归并后的凭据: %+v", cred)
		}
		return nil
	})
	res, err := s.Test(context.Background(), &TestInput{Provider: "cloudflare", APIToken: "tok"})
	if err != nil {
		t.Fatalf("测试连接不应报错: %v", err)
	}
	if !res.OK || strings.Compare(res.Provider, "cloudflare") != 0 {
		t.Fatalf("结果错误: %+v", res)
	}

	RegisterCredentialVerifier(func(ctx context.Context, cred *Credentials) error {
		return errors.New("Cloudflare 接口失败: 无效令牌 (9109)")
	})
	res, err = s.Test(context.Background(), &TestInput{Provider: "cloudflare", APIToken: "bad"})
	if err != nil {
		t.Fatalf("校验失败应随 200 返回而非错误: %v", err)
	}
	if res.OK || strings.Compare(res.Message, "") == 0 {
		t.Fatalf("失败结果错误: %+v", res)
	}
}
