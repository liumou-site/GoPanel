// defaults_test.go 默认主配置生成的往返测试：生成 → 加载 → 断言默认值。
package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteDefaultConfigAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gopanel", "config.toml")
	dbFile := filepath.Join(t.TempDir(), "data", "gopanel.db")
	installDir := t.TempDir()
	if err := WriteDefaultConfig(path, dbFile, installDir); err != nil {
		t.Fatalf("生成默认配置失败: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("加载默认配置失败: %v", err)
	}
	if strings.Compare(cfg.InstallDir, installDir) != 0 {
		t.Fatalf("安装目录 = %q, want %q", cfg.InstallDir, installDir)
	}
	if !cfg.Server.TLSEnable {
		t.Fatal("默认配置应开启 HTTPS（tls_enable = true）")
	}
	if !cfg.Server.CookieSecure {
		t.Fatal("默认配置应开启 cookie_secure")
	}
	if cfg.Server.Port != DefaultPort {
		t.Fatalf("默认端口 = %d, want %d", cfg.Server.Port, DefaultPort)
	}
	if strings.Compare(cfg.DB.Type, DriverSQLite) != 0 {
		t.Fatalf("默认数据库类型 = %q, want %q", cfg.DB.Type, DriverSQLite)
	}
	if strings.Compare(cfg.DB.Database, dbFile) != 0 {
		t.Fatalf("sqlite 数据文件 = %q, want %q", cfg.DB.Database, dbFile)
	}
	if !cfg.ConfigFound {
		t.Fatal("生成的配置文件应被识别为已存在")
	}
}

// 显式关闭 HTTPS：生成的配置写 tls_enable = false 后应生效（默认开启不吞掉显式值）
func TestExplicitTLSDisableWinsOverDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	content := `
[server]
tls_enable = false
cookie_secure = false
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}
	if cfg.Server.TLSEnable {
		t.Fatal("显式 tls_enable = false 不应被默认值覆盖")
	}
	if cfg.Server.CookieSecure {
		t.Fatal("显式 cookie_secure = false 不应被默认值覆盖")
	}
}

// 环境变量覆盖：GOPANEL_SERVER_TLS_ENABLE=false 优先于内置默认值
func TestEnvOverrideTLSDisable(t *testing.T) {
	t.Setenv(EnvServerTLSEnable, "false")
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}
	if cfg.Server.TLSEnable {
		t.Fatal("环境变量 GOPANEL_SERVER_TLS_ENABLE=false 应关闭 HTTPS")
	}
}

// 幂等：已存在的配置文件不被覆盖
func TestWriteDefaultConfigIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("# custom"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteDefaultConfig(path, "", ""); err != nil {
		t.Fatalf("重复生成不应报错: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Compare(string(data), "# custom") != 0 {
		t.Fatalf("已存在的配置文件不应被覆盖，实际内容: %q", string(data))
	}
}
