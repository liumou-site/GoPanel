package ssl

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"
	dnsaccountdata "cnb.cool/liumou178/GoPanel/internal/model/dnsaccount"
	notifydata "cnb.cool/liumou178/GoPanel/internal/model/notify"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasklog "cnb.cool/liumou178/GoPanel/internal/service/tasklog"

	"cnb.cool/liumou178/GoPanel/internal/config"
	notifysvc "cnb.cool/liumou178/GoPanel/internal/service/notify"
	store "cnb.cool/liumou178/GoPanel/internal/store"

	"cnb.cool/liumou178/GoPanel/internal/service/dnsaccount"
	"cnb.cool/liumou178/GoPanel/internal/service/ssl/acme"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// 云平台签发/续期的后台任务化：用桩客户端跑完整任务链路，
// 验证「请求只创建任务 → 步骤推进 → 证书落库 → 私钥落盘 → 成功摘要」，
// 且失败时不产生脏数据（这正是同步等待被前端超时打断时最容易踩的坑）。

// stubACMEIssuer 可编程的 ACME 客户端桩
type stubACMEIssuer struct {
	// progress 阶段进度回调（模拟真实客户端的分阶段回显）
	progress []string
	// result 返回的签发结果（nil 时用默认自签证书）
	result *acme.IssueResult
	// err 返回的错误
	err error
	// block 非空时 Issue 阻塞直到该 channel 关闭（用于防重入测试）
	block chan struct{}
	// calls Issue 调用次数
	calls int
}

func (s *stubACMEIssuer) Issue(ctx context.Context, req *acme.IssueRequest) (*acme.IssueResult, error) {
	s.calls++
	for _, msg := range s.progress {
		if req.Progress != nil {
			req.Progress(msg)
		}
	}
	if s.block != nil {
		select {
		case <-s.block:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if s.err != nil {
		return nil, s.err
	}
	if s.result != nil {
		return s.result, nil
	}
	return selfSignedResult()
}

// selfSignedResult 造一份结构完整的签发结果（证书解析、指纹计算都要用到）
func selfSignedResult() (*acme.IssueResult, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(20261003),
		Subject:      pkix.Name{CommonName: `stub-ca`},
		NotBefore:    now,
		NotAfter:     now.Add(90 * 24 * time.Hour),
		DNSNames:     []string{`a.example.com`},
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	certPEM := string(pem.EncodeToMemory(&pem.Block{Type: `CERTIFICATE`, Bytes: der}))
	keyPEM := string(pem.EncodeToMemory(&pem.Block{
		Type: `RSA PRIVATE KEY`, Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	return &acme.IssueResult{
		CertPEM:     certPEM,
		KeyPEM:      keyPEM,
		Issuer:      leaf.Issuer.CommonName,
		Serial:      `20261003`,
		NotBefore:   leaf.NotBefore,
		NotAfter:    leaf.NotAfter,
		Certificate: leaf,
	}, nil
}

// newSSLTestEnv 准备测试环境：内存库 + 桩客户端 + 桩 DNS 凭据 + 临时私钥目录
func newSSLTestEnv(t *testing.T, stub *stubACMEIssuer) {
	t.Helper()
	db, err := store.Open(config.DB{Type: `sqlite`, Database: filepath.Join(t.TempDir(), `ssl.db`)})
	if err != nil {
		t.Fatalf(`打开测试库失败: %v`, err)
	}
	if err := db.AutoMigrate(&taskdata.Task{}, &certificatedata.Certificate{}, &notifydata.Message{}); err != nil {
		t.Fatalf(`迁移测试表失败: %v`, err)
	}
	store.SetDefault(db)
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	// 任务日志落在临时目录：别把测试产生的 .task 文件写进仓库工作目录
	tasklog.SetDir(t.TempDir())
	t.Cleanup(func() { tasklog.SetDir(``) })

	oldIssuer, oldResolver, oldKeyDir := acmeIssuer, dnsAccountResolver, keyDir
	oldLoader, oldManaged := dnsAccountLoader, dnsManagedAccountResolver
	acmeIssuer = func(string) (acmeIssuerClient, error) { return stub, nil }
	RegisterDNSAccountResolver(func(string) (*acme.Credentials, error) {
		return &acme.Credentials{Provider: `stub`, AccessKey: `ak`, AccessSecret: `sk`}, nil
	})
	// 渠道配对校验读账号元信息：测试里统一给一个未绑定厂商渠道的账号，
	// 于是官方 CA / 自定义网关这类「谁都能用」的组合一路畅通。
	// Enabled 必须为 on：签发 / 续期前的账号可用性前置校验会拦下停用账号
	// （见 acme_issue.go 的 checkDNSAccount）。
	RegisterDNSAccountLoader(func(string) (*dnsaccountdata.Account, error) {
		return &dnsaccountdata.Account{
			Name: `stub-account`, Provider: dnsaccountdata.ProviderAliyun,
			CertProvider: dnsaccountdata.CertProviderACME, Enabled: `on`,
		}, nil
	})
	RegisterDNSManagedAccountResolver(func(string) (*dnsaccount.Credentials, error) {
		return &dnsaccount.Credentials{
			Provider: dnsaccountdata.ProviderAliyun, AccessKey: `ak`, AccessSecret: `sk`,
		}, nil
	})
	keyDir = t.TempDir()
	t.Cleanup(func() {
		acmeIssuer, dnsAccountResolver, keyDir = oldIssuer, oldResolver, oldKeyDir
		dnsAccountLoader, dnsManagedAccountResolver = oldLoader, oldManaged
	})
}

// waitTask 等待任务进入终态并返回任务行
func waitTask(t *testing.T, id string) *taskdata.Task {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		m, err := tasksvc.Svc.Get(id)
		if err == nil && m.IsTerminal() {
			return m
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal(`等待任务终态超时`)
	return nil
}

// TestIssueACMETaskSuccess 签发任务：请求立即拿到 task_id，步骤/日志/摘要齐全，
// 证书落库且私钥写入 0600 文件。
func TestIssueACMETaskSuccess(t *testing.T) {
	stub := &stubACMEIssuer{progress: []string{
		`使用 CA 目录地址：https://acme-stub/directory`,
		`已写入 DNS TXT 记录：_acme-challenge.a.example.com`,
	}}
	newSSLTestEnv(t, stub)

	taskID, err := NewService().IssueACMETask(&ACMEInput{
		Name: `unit-test-cert`, Domains: []string{`a.example.com`},
		CA: `letsencrypt`, DNSAccountUuid: `0192d3e4-0000-7000-8000-000000000001`, KeyType: `2048`,
	})
	if err != nil {
		t.Fatalf(`创建签发任务失败: %v`, err)
	}
	if strings.Compare(taskID, ``) == 0 {
		t.Fatal(`应返回任务 ID`)
	}
	if stub.calls != 0 {
		t.Fatal(`创建请求不应同步执行签发（必须后台执行，否则又会前端超时）`)
	}

	m := waitTask(t, taskID)
	if strings.Compare(m.Status, taskdata.StatusSuccess) != 0 {
		t.Fatalf(`任务应成功: %s / %s`, m.Status, m.ErrorMsg)
	}
	if m.Progress != 100 {
		t.Fatalf(`完成进度应为 100: %d`, m.Progress)
	}
	if strings.Compare(m.Type, taskdata.TypeCertificate) != 0 || strings.Compare(m.Operate, taskdata.OperateIssue) != 0 {
		t.Fatalf(`任务分组/操作不符: %s/%s`, m.Type, m.Operate)
	}
	if !strings.Contains(m.Name, `a.example.com`) {
		t.Fatalf(`任务名应含覆盖域名: %q`, m.Name)
	}
	// 步骤名与 ACME 阶段回显都应进日志，前端「详情步骤信息」据此展示
	for _, want := range []string{`准备签发环境`, `DNS-01 验证并申请证书`, `写入证书与私钥`,
		`_acme-challenge.a.example.com`} {
		if !strings.Contains(m.Logs, want) {
			t.Errorf(`任务日志缺少 %q: %s`, want, m.Logs)
		}
	}
	// 成功摘要会进站内通知
	if !strings.Contains(m.Result, `a.example.com`) || !strings.Contains(m.Result, `stub-ca`) {
		t.Fatalf(`成功摘要应含域名与签发者: %q`, m.Result)
	}
	assertNotify(t, `任务完成`, `a.example.com`)

	row, err := certificateRepo.GetBy(&certificatedata.QueryRequest{Name: strPtr(`unit-test-cert`)})
	if err != nil {
		t.Fatalf(`证书应已落库: %v`, err)
	}
	if strings.Compare(row.Source, certificatedata.CertSourceACME) != 0 || strings.Compare(row.CertPEM, ``) == 0 {
		t.Fatalf(`证书来源/内容不符: %s`, row.Source)
	}
	if row.NotAfter == 0 || strings.Compare(row.Issuer, `stub-ca`) != 0 {
		t.Fatalf(`证书有效期/签发者未写回: %d %s`, row.NotAfter, row.Issuer)
	}
	if _, err := os.Stat(KeyPath(row.Uuid)); err != nil {
		t.Fatalf(`私钥文件应已写入 %s: %v`, KeyPath(row.Uuid), err)
	}
}

// TestIssueACMETaskFailureKeepsNoDirtyData 签发失败：任务失败且不落库脏数据
func TestIssueACMETaskFailureKeepsNoDirtyData(t *testing.T) {
	stub := &stubACMEIssuer{err: errors.New(`CA 拒绝了订单`)}
	newSSLTestEnv(t, stub)

	taskID, err := NewService().IssueACMETask(&ACMEInput{
		Name: `failed-cert`, Domains: []string{`b.example.com`},
		CA: `letsencrypt`, DNSAccountUuid: `0192d3e4-0000-7000-8000-000000000001`, KeyType: `2048`,
	})
	if err != nil {
		t.Fatalf(`创建任务本身应成功: %v`, err)
	}
	m := waitTask(t, taskID)
	if strings.Compare(m.Status, taskdata.StatusFailed) != 0 || !strings.Contains(m.ErrorMsg, `CA 拒绝了订单`) {
		t.Fatalf(`任务应失败并带原因: %s / %s`, m.Status, m.ErrorMsg)
	}
	if n, _ := certificateRepo.Count(&certificatedata.QueryRequest{Name: strPtr(`failed-cert`)}); n != 0 {
		t.Fatalf(`失败不应落库证书: %d`, n)
	}
}

// TestIssueACMETaskRejectsBadInput 廉价校验在创建任务前同步返回（不建注定失败的任务）
func TestIssueACMETaskRejectsBadInput(t *testing.T) {
	newSSLTestEnv(t, &stubACMEIssuer{})
	svc := NewService()

	if _, err := svc.IssueACMETask(&ACMEInput{Name: `no-dns`, Domains: []string{`c.example.com`}}); !errors.Is(err, ErrDNSAccountRequired) {
		t.Fatalf(`缺少 DNS 账号应同步报错: %v`, err)
	}
	if _, err := svc.IssueACMETask(&ACMEInput{Name: `ip-cert`, Domains: []string{`10.0.0.1`}, DNSAccountUuid: `0192d3e4-0000-7000-8000-000000000001`}); !errors.Is(err, ErrInvalidDomainsForACME) {
		t.Fatalf(`IP 应同步报错: %v`, err)
	}
	if list, _, err := tasksvc.Svc.List(&taskdata.QueryRequest{Size: 10}); err != nil || len(list) != 0 {
		t.Fatalf(`校验失败不应留下任务记录: %d %v`, len(list), err)
	}
}

// assertNotify 断言站内通知里出现了指定内容（任务终态自动接入通知系统）
func assertNotify(t *testing.T, titlePart, contentPart string) {
	t.Helper()
	// 通知写入发生在任务终态落库之后，短暂等待避免时序抖动
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		res, _ := notifysvc.Svc.Page(&notifydata.QueryRequest{Page: 1, Size: 50})
		for i := range res.List {
			m := res.List[i]
			if strings.Contains(m.Title, titlePart) && strings.Contains(m.Content, contentPart) {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf(`站内通知未包含 %q / %q`, titlePart, contentPart)
}

// strPtr 字符串指针（仓储查询入参）
func strPtr(v string) *string { return &v }
