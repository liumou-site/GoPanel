package config

import (
	"path/filepath"
	"strings"
	"testing"
)

// ---------- Issue #111：通用前缀（DB_*）与启动自检 ----------

// 通用前缀环境变量此前被静默忽略，容器里表现为
// 「不支持的数据库类型: ""」并在重启循环中反复报错。
func TestLoadGenericDBEnvPrefix(t *testing.T) {
	t.Setenv("DB_TYPE", "postgres")
	t.Setenv("DB_HOST", "db.internal")
	t.Setenv("DB_PORT", "5433")
	t.Setenv("DB_USER", "gopanel")
	t.Setenv("DB_PASSWORD", "s3cret")
	t.Setenv("DB_NAME", "gopanel")

	cfg, err := Load(filepath.Join(t.TempDir(), "not-exist.toml"))
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if cfg.DB.Type != DriverPostgres {
		t.Fatalf("DB_TYPE 未生效: %q", cfg.DB.Type)
	}
	if cfg.DB.Host != "db.internal:5433" {
		t.Fatalf("DB_HOST/DB_PORT 未生效: %q", cfg.DB.Host)
	}
	if cfg.DB.Database != "gopanel" || cfg.DB.User != "gopanel" || cfg.DB.Password != "s3cret" {
		t.Fatalf("连接字段未生效: %+v", cfg.DB)
	}
}

// GOPANEL_ 前缀优先于通用前缀（同时设置时以 GOPANEL_ 为准）
func TestGopanelPrefixWinsOverGenericPrefix(t *testing.T) {
	t.Setenv("DB_TYPE", "postgres")
	t.Setenv("GOPANEL_DB_TYPE", "sqlite")

	cfg, err := Load(filepath.Join(t.TempDir(), "not-exist.toml"))
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if cfg.DB.Type != DriverSQLite {
		t.Fatalf("GOPANEL_DB_TYPE 应优先: %q", cfg.DB.Type)
	}
}

// 空类型不再直接报错：回退默认类型（sqlite）并补齐默认数据文件与监听端口。
// 宿主机解压即启动：不需要任何外部数据库，数据落在 data/gopanel.db。
func TestEmptyDBTypeFallsBackToSQLite(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "not-exist.toml"))
	if err != nil {
		t.Fatalf("空 db.type 不应报错: %v", err)
	}
	if cfg.DB.Type != DriverSQLite || DefaultDBType != DriverSQLite {
		t.Fatalf("默认类型 = %q, want %q", cfg.DB.Type, DriverSQLite)
	}
	if cfg.DB.Database != DefaultSQLiteFile {
		t.Fatalf("默认数据文件 = %q, want %q", cfg.DB.Database, DefaultSQLiteFile)
	}
	if got := cfg.DB.DSN(); got != DefaultSQLiteFile {
		t.Fatalf("默认 DSN = %q, want %q", got, DefaultSQLiteFile)
	}
	if cfg.Server.Port != DefaultPort {
		t.Fatalf("默认端口 = %d, want %d", cfg.Server.Port, DefaultPort)
	}
}

// 默认 sqlite 不得依赖外部数据库：建连只用到数据文件路径，连接摘要与日志里
// 不出现 3306 / 库名 / 用户名一类 MySQL 遗留字段。
func TestDefaultSQLiteNeedsNoExternalDB(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "not-exist.toml"))
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	summary := cfg.DB.Summary()
	if !strings.Contains(summary, "type=sqlite") || !strings.Contains(summary, DefaultSQLiteFile) {
		t.Fatalf("默认连接摘要异常: %s", summary)
	}
	if strings.Contains(summary, "3306") || strings.Contains(summary, "host=") {
		t.Fatalf("默认不应带 MySQL 网络连接信息: %s", summary)
	}
}

// 显式指定 mysql 仍然完全按老规则解析（默认值只影响「未配置」场景）。
func TestExplicitMySQLKeepsNetworkDefaults(t *testing.T) {
	t.Setenv("DB_TYPE", "mysql")
	t.Setenv("GOPANEL_DB_TYPE", "")
	cfg, err := Load(filepath.Join(t.TempDir(), "not-exist.toml"))
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if cfg.DB.Type != DriverMySQL {
		t.Fatalf("DB_TYPE 未生效: %q", cfg.DB.Type)
	}
	if got, want := cfg.DB.DSN(), ":@tcp(127.0.0.1:3306)/?charset=utf8mb4&parseTime=true&loc=Local"; got != want {
		t.Fatalf("MySQL 默认 DSN = %q, want %q", got, want)
	}
}

// 非法类型报错需可定位：带上可选值与对应环境变量名
func TestInvalidDBTypeErrorIsActionable(t *testing.T) {
	t.Setenv("DB_TYPE", "oracle")
	_, err := Load(filepath.Join(t.TempDir(), "not-exist.toml"))
	if err == nil {
		t.Fatal("非法 db.type 应报错")
	}
	msg := err.Error()
	for _, want := range []string{"oracle", "mysql", "postgres", "sqlite", "DB_TYPE"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("错误信息缺少 %q: %s", want, msg)
		}
	}
}

// 数据库类型别名归一化 + SQLite 默认数据文件
func TestDBTypeNormalizeAndSQLiteDefault(t *testing.T) {
	cases := map[string]string{
		"":           DefaultDBType,
		"MariaDB":    DriverMySQL,
		"PostgreSQL": DriverPostgres,
		"pgsql":      DriverPostgres,
		"sqlite3":    DriverSQLite,
		"  mysql  ":  DriverMySQL,
	}
	for in, want := range cases {
		got, err := NormalizeDBType(in)
		if err != nil {
			t.Fatalf("NormalizeDBType(%q) 报错: %v", in, err)
		}
		if got != want {
			t.Fatalf("NormalizeDBType(%q) = %q, want %q", in, got, want)
		}
	}

	t.Setenv("DB_TYPE", "sqlite")
	cfg, err := Load(filepath.Join(t.TempDir(), "not-exist.toml"))
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if cfg.DB.Database != DefaultSQLiteFile {
		t.Fatalf("SQLite 默认路径 = %q, want %q", cfg.DB.Database, DefaultSQLiteFile)
	}
}
