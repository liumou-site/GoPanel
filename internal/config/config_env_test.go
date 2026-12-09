package config

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestEnvDBDatabase mysql/postgres 形态下 GOPANEL_DB_DATABASE 落到 db.database。
func TestEnvDBDatabase(t *testing.T) {
	t.Setenv("GOPANEL_DB_TYPE", "mysql")
	t.Setenv(EnvDBDatabase, "gopanel_db")

	cfg, err := Load(filepath.Join(t.TempDir(), "not-exist.toml"))
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if strings.Compare(cfg.DB.Database, "gopanel_db") != 0 {
		t.Fatalf("GOPANEL_DB_DATABASE 未生效: %q", cfg.DB.Database)
	}
}

// TestEnvDBDatabaseSQLitePath SQLite 形态下同一变量就是数据文件路径。
func TestEnvDBDatabaseSQLitePath(t *testing.T) {
	t.Setenv("GOPANEL_DB_TYPE", "sqlite")
	t.Setenv(EnvDBDatabase, "/data/gopanel.db")

	cfg, err := Load(filepath.Join(t.TempDir(), "not-exist.toml"))
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if strings.Compare(cfg.DB.Database, "/data/gopanel.db") != 0 {
		t.Fatalf("SQLite 数据文件未生效: %q", cfg.DB.Database)
	}
}

// TestEnvServerPort GOPANEL_SERVER_PORT 是 server.port 的唯一环境变量。
func TestEnvServerPort(t *testing.T) {
	t.Setenv(EnvServerPort, "18080")
	cfg, err := Load(filepath.Join(t.TempDir(), "not-exist.toml"))
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if cfg.Server.Port != 18080 {
		t.Fatalf("GOPANEL_SERVER_PORT 未生效: %d", cfg.Server.Port)
	}
}

// TestEnvSysEnv GOPANEL_SYS_ENV 是 sys.env 的唯一环境变量。
func TestEnvSysEnv(t *testing.T) {
	t.Setenv(EnvSysEnv, "dev")
	cfg, err := Load(filepath.Join(t.TempDir(), "not-exist.toml"))
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if strings.Compare(cfg.Sys.Env, "dev") != 0 {
		t.Fatalf("GOPANEL_SYS_ENV 未生效: %q", cfg.Sys.Env)
	}
}

// TestEnvBaseURLToSiteURL GOPANEL_BASE_URL 落到 server.site_url：
// 安装完成后打印访问地址时优先用它（域名 / 反代部署场景）。
func TestEnvBaseURLToSiteURL(t *testing.T) {
	t.Setenv(EnvBaseURL, "https://panel.example.com")
	t.Setenv(EnvServerPort, "18080")

	cfg, err := Load(filepath.Join(t.TempDir(), "not-exist.toml"))
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if strings.Compare(cfg.Server.SiteURL, "https://panel.example.com") != 0 {
		t.Fatalf("GOPANEL_BASE_URL 未落到 server.site_url: %q", cfg.Server.SiteURL)
	}
	if cfg.Server.Port != 18080 {
		t.Fatalf("端口解析受影响: %d", cfg.Server.Port)
	}
}
