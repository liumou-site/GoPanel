package ssl

import (
	"context"
	"errors"
	"strings"
	"testing"

	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"
	dnsaccountdata "cnb.cool/liumou178/GoPanel/internal/model/dnsaccount"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	"cnb.cool/liumou178/GoPanel/internal/service/dnsaccount"
	"cnb.cool/liumou178/GoPanel/internal/service/ssl/certprovider"
)

// 「选哪家厂商就走哪家的申请接口」的链路测试：
// 厂商通道不经 CA 目录、不构造 ACME 客户端；跨厂商组合在准备阶段即被拒。

// stubSigner 可编程的云厂商证书服务桩
type stubSigner struct {
	name    string
	applied []string
	result  *certprovider.IssueResult
	err     error
}

func (s *stubSigner) Name() string { return s.name }

func (s *stubSigner) Apply(_ context.Context, req *certprovider.IssueRequest) (string, error) {
	if s.err != nil {
		return ``, s.err
	}
	s.applied = append(s.applied, req.Domains...)
	return `order-123`, nil
}

func (s *stubSigner) Wait(context.Context, string, *certprovider.IssueRequest) (*certprovider.IssueResult, error) {
	if s.err != nil {
		return nil, s.err
	}
	if s.result != nil {
		return s.result, nil
	}
	base, err := selfSignedResult()
	if err != nil {
		return nil, err
	}
	return &certprovider.IssueResult{
		CertPEM: base.CertPEM, KeyPEM: base.KeyPEM,
		Issuer: `stub-vendor`, Serial: `abc123`,
	}, nil
}

// newProviderTestEnv 只替换云厂商证书服务客户端与账号凭据解析
func newProviderTestEnv(t *testing.T, provider, channel string, signer certprovider.Signer) {
	t.Helper()
	newSSLTestEnv(t, &stubACMEIssuer{})
	oldLoader, oldManaged := dnsAccountLoader, dnsManagedAccountResolver
	oldSigner := providerSigner
	RegisterDNSAccountLoader(func(string) (*dnsaccountdata.Account, error) {
		// Enabled: on —— 签发前的账号可用性校验会拦下停用账号
		return &dnsaccountdata.Account{
			Name: `vendor-account`, Provider: provider, CertProvider: channel, Enabled: `on`,
		}, nil
	})
	RegisterDNSManagedAccountResolver(func(string) (*dnsaccount.Credentials, error) {
		return &dnsaccount.Credentials{
			Provider: provider, AccessKey: `ak`, AccessSecret: `sk`, Region: `cn-north-4`,
		}, nil
	})
	providerSigner = func(*dnsaccount.Credentials) (certprovider.Signer, error) { return signer, nil }
	t.Cleanup(func() {
		dnsAccountLoader, dnsManagedAccountResolver = oldLoader, oldManaged
		providerSigner = oldSigner
	})
}

// TestIssueACMETaskUsesVendorAPI 厂商通道：证书落库、签发者来自厂商接口
func TestIssueACMETaskUsesVendorAPI(t *testing.T) {
	signer := &stubSigner{name: `阿里云数字证书服务`}
	newProviderTestEnv(t, dnsaccountdata.ProviderAliyun,
		dnsaccountdata.CertProviderAliyun, signer)

	taskID, err := NewService().IssueACMETask(&ACMEInput{
		Name: `vendor-cert`, Domains: []string{`a.example.com`},
		CA:             certificatedata.AliyunCAS,
		DNSAccountUuid: `0192d3e4-0000-7000-8000-000000000001`, KeyType: `2048`,
	})
	if err != nil {
		t.Fatalf(`创建签发任务失败: %v`, err)
	}
	m := waitTask(t, taskID)
	if strings.Compare(m.Status, taskdata.StatusSuccess) != 0 {
		t.Fatalf(`任务应成功: %s / %s`, m.Status, m.ErrorMsg)
	}
	if len(signer.applied) == 0 {
		t.Fatal(`厂商通道应向厂商接口提交申请`)
	}
	// 日志里能看出走的是厂商接口而不是 CA 目录
	if !strings.Contains(m.Logs, `云厂商自有证书接口`) {
		t.Errorf(`任务日志应回显厂商通道: %s`, m.Logs)
	}
	row, err := certificateRepo.GetBy(&certificatedata.QueryRequest{Name: strPtr(`vendor-cert`)})
	if err != nil {
		t.Fatalf(`证书应已落库: %v`, err)
	}
	if strings.Compare(row.Issuer, `stub-vendor`) != 0 {
		t.Fatalf(`签发者应来自厂商接口: %q`, row.Issuer)
	}
	if strings.Compare(row.Fingerprint, ``) == 0 || row.NotAfter == 0 {
		t.Fatal(`厂商通道也要补齐指纹与有效期`)
	}
}

// TestIssueACMETaskRejectsCrossVendor 跨厂商组合：准备阶段就拒绝，不发任何请求
func TestIssueACMETaskRejectsCrossVendor(t *testing.T) {
	signer := &stubSigner{name: `腾讯云 SSL 证书服务`}
	newProviderTestEnv(t, dnsaccountdata.ProviderAliyun,
		dnsaccountdata.CertProviderACME, signer)

	_, err := NewService().IssueACMETask(&ACMEInput{
		Name: `cross-cert`, Domains: []string{`a.example.com`},
		CA:             certificatedata.TencentSSL,
		DNSAccountUuid: `0192d3e4-0000-7000-8000-000000000002`, KeyType: `2048`,
	})
	if !errors.Is(err, certprovider.ErrChannelMismatch) {
		t.Fatalf(`跨厂商组合应被拒: %v`, err)
	}
	if len(signer.applied) != 0 {
		t.Fatal(`被拒的组合不应向任何厂商接口发请求`)
	}
}

// TestPrepareStandardEnvForOfficialCA 官方 CA：仍走 ACME 客户端，不碰厂商接口
func TestPrepareStandardEnvForOfficialCA(t *testing.T) {
	newProviderTestEnv(t, dnsaccountdata.ProviderAliyun,
		dnsaccountdata.CertProviderACME, &stubSigner{name: `unused`})

	m := &certificatedata.Certificate{
		CA: certificatedata.LetsEncrypt, DNSAccountUuid: `acc-1`,
	}
	m.ApplyDefaults()
	env, err := NewService().prepareACMEEnv(m)
	if err != nil {
		t.Fatalf(`官方 CA 应走标准 ACME 通道: %v`, err)
	}
	if env.provider != nil {
		t.Fatal(`官方 CA 不应构造厂商证书客户端`)
	}
	if env.client == nil || strings.Compare(env.directory, ``) == 0 {
		t.Fatal(`标准通道应备好 CA 目录与客户端`)
	}
	if env.cred == nil {
		t.Fatal(`标准通道应备好 DNS-01 凭据`)
	}
}
