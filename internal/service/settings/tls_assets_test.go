package settings

// tls_assets_test.go 证书资产接入面板 HTTPS 的语义：
// 资产导出（选择即绑定）、未绑定资产不联动、粘贴导入不绑定。

import (
	"crypto/tls"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"
	"cnb.cool/liumou178/GoPanel/internal/repository/certificate"
	"cnb.cool/liumou178/GoPanel/internal/secret"
	"cnb.cool/liumou178/GoPanel/internal/service/ssl"
	tlscert "cnb.cool/liumou178/GoPanel/internal/service/tlscert"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// newTlsTestEnv 独立 sqlite 库 + 证书目录注入（源 KV 与资产表都在测试库）。
func newTlsTestEnv(t *testing.T) (workDir string) {
	t.Helper()
	t.Setenv(secret.EnvKey, `gopanel-tls-assets-test-key`)
	workDir = t.TempDir()
	db, err := store.Open(config.DB{Type: `sqlite`, Database: filepath.ToSlash(filepath.Join(workDir, `tls.db`))})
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
	certDir := filepath.Join(workDir, `tls`)
	prev := tlsCertDir
	tlsCertDir = func() string { return certDir }
	t.Cleanup(func() { tlsCertDir = prev })
	if err := tlscert.EnsureSelfSigned(certDir); err != nil {
		t.Fatalf("自建证书生成失败: %v", err)
	}
	return workDir
}

// seedManualAsset 造一张手工导入的证书资产：证书 PEM 用自建证书、私钥按
// ssl 包的落盘口径写到 data/ssl/keys/<uuid>.key（相对工作目录），用后清理。
func seedManualAsset(t *testing.T, workDir, name string) string {
	t.Helper()
	certPEM, err := os.ReadFile(tlscert.SelfCertPath(filepath.Join(workDir, `tls`)))
	if err != nil {
		t.Fatal(err)
	}
	keyPEM, err := os.ReadFile(filepath.Join(workDir, `tls`, `server.key`))
	if err != nil {
		t.Fatal(err)
	}
	uuid := `tls-asset-` + name
	m := &certificatedata.Certificate{
		Uuid: uuid, Name: name, Domains: `panel.local`,
		Source: certificatedata.CertSourceManual, CertPEM: string(certPEM),
	}
	if err := certificate.New().Create(m); err != nil {
		t.Fatalf("造资产失败: %v", err)
	}
	keyPath := ssl.KeyPath(uuid)
	if err := os.MkdirAll(filepath.Dir(keyPath), 0o700); err != nil {
		t.Fatalf("创建私钥目录失败: %v", err)
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		t.Fatalf("预置资产私钥失败: %v", err)
	}
	t.Cleanup(func() { _ = os.Remove(keyPath) })
	return uuid
}

// TestTlsAssetsListed 资产列表随证书管理同步（选择器的数据源）。
func TestTlsAssetsListed(t *testing.T) {
	workDir := newTlsTestEnv(t)
	seedManualAsset(t, workDir, `a`)
	assets := TlsAssets()
	if len(assets) != 1 || strings.Compare(assets[0].Uuid, `tls-asset-a`) != 0 || strings.Compare(assets[0].Name, `a`) != 0 {
		t.Fatalf("资产摘要不符: %+v", assets)
	}
}

// TestExportAssetBindsAndSyncs 选择资产导出：custom 生效并记录绑定；
// 绑定资产的更新触发联动重导；未绑定资产不联动。
func TestExportAssetBindsAndSyncs(t *testing.T) {
	workDir := newTlsTestEnv(t)
	uuid := seedManualAsset(t, workDir, `b`)
	if err := ExportAssetToTls(uuid); err != nil {
		t.Fatalf("资产导出失败: %v", err)
	}
	if got := tlscert.ActiveSource(); strings.Compare(got, tlscert.SourceCustom) != 0 {
		t.Fatalf("导出后源应为 custom，实际 %s", got)
	}
	if got := tlscert.BoundAsset(); strings.Compare(got, uuid) != 0 {
		t.Fatalf("应记录资产绑定，实际 %q", got)
	}
	dir := filepath.Join(workDir, `tls`)
	if _, err := tls.LoadX509KeyPair(tlscert.CustomCertPath(dir), filepath.Join(dir, `custom.key`)); err != nil {
		t.Fatalf("导出的证书对应可加载: %v", err)
	}
	// 未绑定资产不联动（不应报错、不改变绑定）
	SyncTlsAssetIfBound(`other-uuid`)
	if got := tlscert.BoundAsset(); strings.Compare(got, uuid) != 0 {
		t.Fatalf("未绑定资产的联动不应改变绑定，实际 %q", got)
	}
	// 绑定资产：联动重导（幂等成功，仍为 custom）
	SyncTlsAssetIfBound(uuid)
	if got := tlscert.ActiveSource(); strings.Compare(got, tlscert.SourceCustom) != 0 {
		t.Fatalf("联动后仍应为 custom，实际 %s", got)
	}
}

// TestPasteImportKeepsUnbound 手动粘贴导入不绑定资产（不随资产续期联动）。
func TestPasteImportKeepsUnbound(t *testing.T) {
	workDir := newTlsTestEnv(t)
	dir := filepath.Join(workDir, `tls`)
	certPEM, _ := os.ReadFile(tlscert.SelfCertPath(dir))
	keyPEM, _ := os.ReadFile(filepath.Join(dir, `server.key`))
	if err := tlscert.SaveCustom(dir, string(certPEM), string(keyPEM)); err != nil {
		t.Fatal(err)
	}
	if got := tlscert.BoundAsset(); strings.Compare(got, ``) != 0 {
		t.Fatalf("粘贴导入不应绑定资产，实际 %q", got)
	}
}
