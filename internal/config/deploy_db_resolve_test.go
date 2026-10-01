package config

import (
	"path/filepath"
	"strings"
	"testing"
)

// 1Panel 只填裸名（DB_*）时，必须能解析出与填 GOPANEL_DB_* 相同的配置。
// 这正是 Issue #113 现场：变量面板里填的是 DB_TYPE / DB_HOST / DB_PORT。
func TestBareNamesProduceSameConfigAsPrefixed(t *testing.T) {
	clearDBEnv := func(t *testing.T) {
		t.Helper()
		for _, key := range []string{
			"GOPANEL_DB_TYPE", "GOPANEL_DB_HOST", "GOPANEL_DB_PORT", "GOPANEL_DB_USER",
			"GOPANEL_DB_PASSWORD", "GOPANEL_DB_NAME", "GOPANEL_DB_PATH", "GOPANEL_DB_FILE",
			"GOPANEL_DB_PREFIX", "GOPANEL_DB_DEBUG", "GOPANEL_DB_CHARSET", EnvDBPath,
			"DB_TYPE", "DB_HOST", "DB_PORT", "DB_USER", "DB_PASSWORD", "DB_NAME",
			"DB_DATABASE", "DB_PATH", "DB_FILE", "DB_PREFIX", "DB_DEBUG", "DB_CHARSET",
		} {
			t.Setenv(key, "")
		}
	}

	load := func(t *testing.T, values map[string]string) *Config {
		t.Helper()
		clearDBEnv(t)
		for k, v := range values {
			t.Setenv(k, v)
		}
		cfg, err := Load(filepath.Join(t.TempDir(), "missing.toml"))
		if err != nil {
			t.Fatalf("加载配置失败: %v", err)
		}
		return cfg
	}

	fields := map[string]string{
		"DB_TYPE":     "postgres",
		"DB_HOST":     "db.internal",
		"DB_PORT":     "5432",
		"DB_USER":     "gopanel",
		"DB_PASSWORD": "gopanel123456",
		"DB_NAME":     "gopanel",
	}

	bare := load(t, fields)

	prefixed := map[string]string{}
	for k, v := range fields {
		prefixed["GOPANEL_"+k] = v
	}
	fromPrefix := load(t, prefixed)

	if bare.DB != fromPrefix.DB {
		t.Fatalf("裸名与带前缀解析结果不一致:\n裸名   %+v\n前缀名 %+v", bare.DB, fromPrefix.DB)
	}
	if bare.DB.Type != DriverPostgres {
		t.Fatalf("DB_TYPE 未生效: %q", bare.DB.Type)
	}
	if bare.DB.Host != "db.internal:5432" {
		t.Fatalf("DB_HOST/DB_PORT 未生效: %q", bare.DB.Host)
	}
	if !strings.HasPrefix(bare.DB.DSN(), "host=db.internal port=5432 ") {
		t.Fatalf("DSN 未使用解析后的连接参数: %q", bare.DB.DSN())
	}
}

// 1Panel 只填了 DB_TYPE / DB_HOST（没填 DB_PORT）时，端口按类型补默认值，
// 不能出现「类型解析到了、端口为 0」导致连接串畸形。
func TestBareNamesWithoutPortFallBackToTypeDefault(t *testing.T) {
	t.Setenv("GOPANEL_DB_TYPE", "")
	t.Setenv("GOPANEL_DB_HOST", "")
	t.Setenv("GOPANEL_DB_PORT", "")
	t.Setenv("DB_TYPE", "postgres")
	t.Setenv("DB_HOST", "127.0.0.1")
	t.Setenv("DB_PORT", "")

	cfg, err := Load(filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}
	if cfg.DB.Host != "127.0.0.1:5432" {
		t.Fatalf("未补 PostgreSQL 默认端口: %q", cfg.DB.Host)
	}
}

// 变量文件里的 DB_PASSWORD 等敏感值只应出现在解析结果中，不得进入摘要日志
func TestDeploymentSummaryRedactsSecrets(t *testing.T) {
	t.Setenv("DB_TYPE", "postgres")
	t.Setenv("DB_HOST", "127.0.0.1")
	t.Setenv("DB_USER", "gopanel")
	t.Setenv("DB_PASSWORD", "gopanel123456")
	t.Setenv("DB_NAME", "gopanel")

	cfg, err := Load(filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}
	if strings.Contains(cfg.DB.Summary(), "gopanel123456") {
		t.Fatalf("连接摘要泄露密码: %s", cfg.DB.Summary())
	}
}
