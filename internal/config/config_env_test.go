package config

import (
	"path/filepath"
	"testing"
)

// TestEnvDBNameAlias 校验 GOPANEL_DB_NAME（文档/编排长期写法）能落到 db.database。
func TestEnvDBNameAlias(t *testing.T) {
	t.Setenv("GOPANEL_DB_TYPE", "mysql")
	t.Setenv(EnvDBName, "gopanel_name_alias")
	t.Setenv(EnvDBPath, "")
	t.Setenv(EnvDBPathBare, "")

	cfg, err := Load(filepath.Join(t.TempDir(), "not-exist.toml"))
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if cfg.DB.Database != "gopanel_name_alias" {
		t.Fatalf("GOPANEL_DB_NAME 未生效: %q", cfg.DB.Database)
	}
}

// TestEnvDBPathWinsOverName SQLite 形态下 GOPANEL_DB_PATH 优先于 GOPANEL_DB_NAME。
func TestEnvDBPathWinsOverName(t *testing.T) {
	t.Setenv("GOPANEL_DB_TYPE", "sqlite")
	t.Setenv(EnvDBName, "db-name-value")
	t.Setenv(EnvDBPath, "/data/gopanel.db")
	t.Setenv(EnvDBPathBare, "")

	cfg, err := Load(filepath.Join(t.TempDir(), "not-exist.toml"))
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if cfg.DB.Database != "/data/gopanel.db" {
		t.Fatalf("GOPANEL_DB_PATH 应优先: %q", cfg.DB.Database)
	}
}

// TestEnvDBPathBareCompat 兼容 1Panel 直填的裸名 DB_PATH。
func TestEnvDBPathBareCompat(t *testing.T) {
	t.Setenv("DB_TYPE", "sqlite")
	t.Setenv(EnvDBName, "")
	t.Setenv(EnvDBPath, "")
	t.Setenv(EnvDBPathBare, "/data/bare.db")

	cfg, err := Load(filepath.Join(t.TempDir(), "not-exist.toml"))
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if cfg.DB.Database != "/data/bare.db" {
		t.Fatalf("裸名 DB_PATH 未生效: %q", cfg.DB.Database)
	}
}

// TestEnvDBPathIgnoredForNetworkDB postgres/mysql 形态下 DB_PATH 不参与库名绑定：
// 编排/1Panel 模板把 DB_PATH 无条件转发进容器（仅 sqlite 有效），
// 不能让它覆盖 DB_NAME，导致 database=<库名>.db 的连接失败。
func TestEnvDBPathIgnoredForNetworkDB(t *testing.T) {
	t.Setenv("GOPANEL_DB_TYPE", "postgres")
	t.Setenv(EnvDBName, "gopanel")
	t.Setenv(EnvDBPath, "/home/gopanel/config/gopanel.db")

	cfg, err := Load(filepath.Join(t.TempDir(), "not-exist.toml"))
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if cfg.DB.Database != "gopanel" {
		t.Fatalf("postgres 形态下 DB_PATH 不应覆盖库名: %q", cfg.DB.Database)
	}
	wantDSN := "host=127.0.0.1 port=5432 user= password= dbname=gopanel sslmode=disable"
	if got := cfg.DB.DSN(); got != wantDSN {
		t.Fatalf("postgres DSN = %q, want %q", got, wantDSN)
	}
}

// TestEnvPortAliases GOPANEL_PORT 与 GOPANEL_SERVER_PORT 均可作为 server.port。
func TestEnvPortAliases(t *testing.T) {
	t.Setenv(EnvServerPort, "")
	t.Setenv(EnvPort, "18080")
	cfg, err := Load(filepath.Join(t.TempDir(), "not-exist.toml"))
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if cfg.Server.Port != 18080 {
		t.Fatalf("GOPANEL_PORT 未生效: %d", cfg.Server.Port)
	}

	t.Setenv(EnvPort, "")
	t.Setenv(EnvServerPort, "18081")
	cfg, err = Load(filepath.Join(t.TempDir(), "not-exist.toml"))
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if cfg.Server.Port != 18081 {
		t.Fatalf("GOPANEL_SERVER_PORT 未生效: %d", cfg.Server.Port)
	}
}

// TestEnvSysEnvAliases GOPANEL_ENV 与 GOPANEL_SYS_ENV 均可作为 sys.env。
func TestEnvSysEnvAliases(t *testing.T) {
	t.Setenv(EnvSysEnv, "")
	t.Setenv(EnvSysEnvAlias, "dev")
	cfg, err := Load(filepath.Join(t.TempDir(), "not-exist.toml"))
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if cfg.Sys.Env != "dev" {
		t.Fatalf("GOPANEL_ENV 未生效: %q", cfg.Sys.Env)
	}

	t.Setenv(EnvSysEnvAlias, "")
	t.Setenv(EnvSysEnv, "prod")
	cfg, err = Load(filepath.Join(t.TempDir(), "not-exist.toml"))
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if cfg.Sys.Env != "prod" {
		t.Fatalf("GOPANEL_SYS_ENV 未生效: %q", cfg.Sys.Env)
	}
}

// TestEnvBaseURLToSiteURL GOPANEL_BASE_URL 落到 server.site_url：
// 安装完成后打印访问地址时优先用它（域名 / 反代部署场景），
// 不能只被 app 层的 -se 读取、配置侧读不到。
func TestEnvBaseURLToSiteURL(t *testing.T) {
	t.Setenv(EnvBaseURL, "https://panel.example.com")
	t.Setenv(EnvPort, "18080")

	cfg, err := Load(filepath.Join(t.TempDir(), "not-exist.toml"))
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if cfg.Server.SiteURL != "https://panel.example.com" {
		t.Fatalf("GOPANEL_BASE_URL 未落到 server.site_url: %q", cfg.Server.SiteURL)
	}
	if cfg.Server.Port != 18080 {
		t.Fatalf("端口解析受影响: %d", cfg.Server.Port)
	}
}
