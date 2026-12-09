package config

import (
	"path/filepath"
	"strings"
	"testing"
)

// 环境变量驱动的数据库配置解析（GOPANEL_DB_*）：端口补全、连接串与脱敏。

// 只填 GOPANEL_DB_TYPE / GOPANEL_DB_HOST（没填 GOPANEL_DB_PORT）时，
// 端口按类型补默认值，不能出现「类型解析到了、端口为 0」导致连接串畸形。
func TestEnvDrivenDBWithoutPortFallsBackToTypeDefault(t *testing.T) {
	t.Setenv("GOPANEL_DB_TYPE", "")
	t.Setenv("GOPANEL_DB_HOST", "")
	t.Setenv("GOPANEL_DB_PORT", "")
	t.Setenv("GOPANEL_DB_TYPE", "postgres")
	t.Setenv("GOPANEL_DB_HOST", "127.0.0.1")
	t.Setenv("GOPANEL_DB_PORT", "")

	cfg, err := Load(filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}
	if strings.Compare(cfg.DB.Host, "127.0.0.1:5432") != 0 {
		t.Fatalf("未补 PostgreSQL 默认端口: %q", cfg.DB.Host)
	}
}

// 环境变量里的 GOPANEL_DB_PASSWORD 等敏感值只应出现在解析结果中，不得进入摘要日志
func TestDBSummaryRedactsSecrets(t *testing.T) {
	t.Setenv("GOPANEL_DB_TYPE", "postgres")
	t.Setenv("GOPANEL_DB_HOST", "127.0.0.1")
	t.Setenv("GOPANEL_DB_USER", "gopanel")
	t.Setenv("GOPANEL_DB_PASSWORD", "gopanel123456")
	t.Setenv("GOPANEL_DB_DATABASE", "gopanel")

	cfg, err := Load(filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}
	if strings.Contains(cfg.DB.Summary(), "gopanel123456") {
		t.Fatalf("连接摘要泄露密码: %s", cfg.DB.Summary())
	}
}
