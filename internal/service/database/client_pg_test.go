package database

import (
	"crypto/tls"
	"strings"
	"testing"
)

func TestPostgresConnConfigNoTLS(t *testing.T) {
	i := DBInfo{Type: `postgresql`, Address: `db.local`, Port: 5433, Username: `u`, Password: `p`, InitialDB: `app`}
	cfg, err := i.postgresConnConfig()
	if err != nil {
		t.Fatalf("构造 PG 配置失败: %v", err)
	}
	if strings.Compare(cfg.Host, `db.local`) != 0 || cfg.Port != 5433 || strings.Compare(cfg.User, `u`) != 0 || strings.Compare(cfg.Database, `app`) != 0 {
		t.Fatalf("连接字段不符: %+v", cfg.Config)
	}
	if cfg.TLSConfig != nil {
		t.Fatal("未启用 SSL 时 TLSConfig 应为 nil")
	}
}

func TestPostgresConnConfigVerifiesCertificate(t *testing.T) {
	i := DBInfo{
		Type: `postgresql`, Address: `db.local`, Username: `u`, Password: `p`, SSL: true,
		RootCert: `-----BEGIN CERTIFICATE-----` + "\n" + `MIIB` + "\n" + `-----END CERTIFICATE-----`,
	}
	// 非法 PEM 应明确报错，而不是静默退回不校验证书。
	if _, err := i.postgresConnConfig(); err == nil {
		t.Fatal("非法 CA 证书应报错")
	}

	// 用系统根证书验证：启用 SSL 且未勾选跳过时必须完整校验证书。
	i.RootCert = ``
	cfg, err := i.postgresConnConfig()
	if err != nil {
		t.Fatalf("构造 PG TLS 配置失败: %v", err)
	}
	if cfg.TLSConfig == nil {
		t.Fatal("启用 SSL 时 TLSConfig 不应为空")
	}
	if cfg.TLSConfig.InsecureSkipVerify {
		t.Fatal("未勾选跳过校验时不得 InsecureSkipVerify")
	}
	if strings.Compare(cfg.TLSConfig.ServerName, `db.local`) != 0 {
		t.Fatalf("ServerName 应为主机名: %q", cfg.TLSConfig.ServerName)
	}
	if cfg.TLSConfig.RootCAs != nil {
		t.Fatal("未提供自定义 CA 时应使用系统根证书（RootCAs=nil）")
	}
}

func TestPostgresConnConfigSkipVerifyStillTLS(t *testing.T) {
	i := DBInfo{Type: `postgresql`, Address: `db.local`, Username: `u`, SSL: true, SkipVerify: true}
	cfg, err := i.postgresConnConfig()
	if err != nil {
		t.Fatalf("构造 PG 配置失败: %v", err)
	}
	if cfg.TLSConfig == nil || !cfg.TLSConfig.InsecureSkipVerify {
		t.Fatal("显式跳过校验时应保留 TLS 并设置 InsecureSkipVerify")
	}
}

func TestTLSConfigKeyDiffersByMaterial(t *testing.T) {
	a := tlsConfigKey(tlsParams{rootCert: `ca-a`, serverName: `db.local`})
	b := tlsConfigKey(tlsParams{rootCert: `ca-b`, serverName: `db.local`})
	if strings.Compare(a, b) == 0 {
		t.Fatal("不同 CA 应生成不同注册名")
	}
	if len(a) != 16 {
		t.Fatalf("注册名长度异常: %d", len(a))
	}
}

func TestBuildTLSMinVersion(t *testing.T) {
	cfg, err := buildTLS(tlsParams{serverName: `db.local`})
	if err != nil {
		t.Fatalf("buildTLS: %v", err)
	}
	if cfg.MinVersion != tls.VersionTLS12 {
		t.Fatalf("TLS 最低版本应为 TLS1.2，实际 %x", cfg.MinVersion)
	}
	if cfg.RootCAs != nil {
		t.Fatal("未提供 CA 时不应覆盖系统根证书")
	}
}

func TestPostgresDSNRefusesInsecureFallback(t *testing.T) {
	if _, err := (DBInfo{Type: `postgresql`, Address: `db`, SSL: true}).DSN(); err == nil {
		t.Fatal("PostgreSQL DSN 不应再返回无法验证证书的连接串")
	}
}
