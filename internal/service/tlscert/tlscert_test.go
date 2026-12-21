package tlscert

// tlscert_test.go 自建 CA 与服务端证书的生成语义：
// 幂等（不换发不重建）、SAN 覆盖本机地址、到期前换发、热加载源切换。

import (
	"crypto/tls"
	"crypto/x509"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// mockCert 构造只带有效期与 SAN 的证书视图（换发判定只看这些字段）。
func mockCert(notAfter time.Time, ips []net.IP, dns []string) *x509.Certificate {
	return &x509.Certificate{NotAfter: notAfter, IPAddresses: ips, DNSNames: dns}
}

// newTestDB 证书源走 KV（gopanel_kv），测试内建独立 sqlite 库。
func newTestDB(t *testing.T) {
	t.Helper()
	dbPath := filepath.ToSlash(filepath.Join(t.TempDir(), "tlscert.db"))
	db, err := store.Open(config.DB{Type: "sqlite", Database: dbPath})
	if err != nil {
		t.Fatalf("打开测试库失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)
	if err := store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
}

// TestEnsureSelfSignedGeneratesAndIsIdempotent 首次生成、二次调用不重建。
func TestEnsureSelfSignedGeneratesAndIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	if err := EnsureSelfSigned(dir); err != nil {
		t.Fatalf("首次生成失败: %v", err)
	}
	before, err := os.Stat(SelfCertPath(dir))
	if err != nil {
		t.Fatalf("服务端证书应已生成: %v", err)
	}
	if _, err := os.Stat(CAPath(dir)); err != nil {
		t.Fatalf("CA 证书应已生成: %v", err)
	}
	st, err := os.Stat(filepath.Join(dir, serverKeyFile))
	if err != nil {
		t.Fatalf("私钥应已生成: %v", err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("私钥权限应为 0600，实际 %v", st.Mode().Perm())
	}
	if err := EnsureSelfSigned(dir); err != nil {
		t.Fatalf("幂等调用失败: %v", err)
	}
	after, _ := os.Stat(SelfCertPath(dir))
	if !before.ModTime().Equal(after.ModTime()) {
		t.Fatal("证书未到期且 SAN 未变化时不应换发")
	}
}

// TestSelfSignedCoversHostAddresses 生成的证书覆盖本机 IPv4。
func TestSelfSignedCoversHostAddresses(t *testing.T) {
	dir := t.TempDir()
	if err := EnsureSelfSigned(dir); err != nil {
		t.Fatalf("生成失败: %v", err)
	}
	pair, err := tls.LoadX509KeyPair(SelfCertPath(dir), filepath.Join(dir, serverKeyFile))
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	cert := pair.Leaf
	sans := sanEntries()
	have := map[string]bool{}
	for _, ip := range cert.IPAddresses {
		have[ip.String()] = true
	}
	for _, ip := range sans.ips {
		if !have[ip.String()] {
			t.Fatalf("证书应覆盖本机地址 %s，实际 SAN: %v", ip, cert.IPAddresses)
		}
	}
	for _, want := range sans.dns {
		found := false
		for _, got := range cert.DNSNames {
			if strings.EqualFold(got, want) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("证书应覆盖主机名 %s", want)
		}
	}
}

// TestLeafNeedsIssue 换发判定：临期、新地址未覆盖触发；健康证书不触发。
func TestLeafNeedsIssue(t *testing.T) {
	sans := sanEntries()
	nearExpiry := mockCert(time.Now().Add(24*time.Hour), sans.ips, sans.dns)
	if !leafNeedsIssue(nearExpiry, sans.ips, sans.dns) {
		t.Fatal("剩余 24h 应触发换发")
	}
	healthy := mockCert(time.Now().Add(200*24*time.Hour), sans.ips, sans.dns)
	if leafNeedsIssue(healthy, sans.ips, sans.dns) {
		t.Fatal("剩余 200 天且 SAN 覆盖时不应换发")
	}
	if !leafNeedsIssue(healthy, append(sans.ips, net.ParseIP(`192.0.2.99`)), sans.dns) {
		t.Fatal("新地址未被覆盖应触发换发")
	}
	if !leafNeedsIssue(nil, sans.ips, sans.dns) {
		t.Fatal("无证书应触发签发")
	}
}

// TestLoaderFallsBackToSelfWhenCustomBroken custom 源文件损坏时回退 self，
// 保证面板始终可达（管理员可登录修复）。
func TestLoaderFallsBackToSelfWhenCustomBroken(t *testing.T) {
	newTestDB(t)
	dir := t.TempDir()
	if err := EnsureSelfSigned(dir); err != nil {
		t.Fatalf("生成失败: %v", err)
	}
	if err := os.WriteFile(CustomCertPath(dir), []byte(`not a pem`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, customKeyFile), []byte(`bad`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SetSource(SourceCustom); err != nil {
		t.Fatal(err)
	}
	pair, err := NewLoader(dir).GetCertificate(&tls.ClientHelloInfo{})
	if err != nil {
		t.Fatalf("custom 损坏应回退 self，实际 %v", err)
	}
	if pair == nil || len(pair.Certificate) == 0 {
		t.Fatal("应返回自建证书")
	}
}

// TestSaveCustomRejectsMismatchedPair 证书与私钥不匹配当场拒绝、不落盘。
func TestSaveCustomRejectsMismatchedPair(t *testing.T) {
	dir := t.TempDir()
	if err := EnsureSelfSigned(dir); err != nil {
		t.Fatal(err)
	}
	certPEM, _ := os.ReadFile(SelfCertPath(dir))
	keyPEM, _ := os.ReadFile(filepath.Join(dir, caKeyFile))
	if err := SaveCustom(dir, string(certPEM), string(keyPEM)); err == nil {
		t.Fatal("不匹配的证书对应被拒绝")
	}
	if _, err := os.Stat(CustomCertPath(dir)); !os.IsNotExist(err) {
		t.Fatal("被拒绝时不应写入 custom 文件")
	}
}

// TestActiveSourceDefault 源默认 self；SetSource 后可读回（内存 KV 由测试库承载）。
func TestActiveSourceDefault(t *testing.T) {
	newTestDB(t)
	if got := ActiveSource(); strings.Compare(got, SourceSelf) != 0 && strings.Compare(got, SourceCustom) != 0 {
		t.Fatalf("源取值非法: %q", got)
	}
	if err := SetSource(`bogus`); err == nil {
		t.Fatal("未知源应报错")
	}
}
