// cli_test.go 命令行入口与配置路径解析的单测。
package apikeycli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
)

// TestRunHelpAndUnknownCommand 帮助 / 空参 / 未知子命令的退出码约定。
func TestRunHelpAndUnknownCommand(t *testing.T) {
	if code := Run([]string{"help"}); code != 0 {
		t.Fatalf("help 退出码 = %d, 期望 0", code)
	}
	if code := Run(nil); code != 2 {
		t.Fatalf("空参退出码 = %d, 期望 2", code)
	}
	if code := Run([]string{"nope"}); code != 2 {
		t.Fatalf("未知子命令退出码 = %d, 期望 2", code)
	}
}

// TestResolveConfigFilePrecedence --config 与 GOPANEL_CONFIG 的优先级。
func TestResolveConfigFilePrecedence(t *testing.T) {
	dir := t.TempDir()
	explicit := filepath.Join(dir, "explicit.toml")
	if err := os.WriteFile(explicit, []byte("[db]\ntype=\"sqlite\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fromEnv := filepath.Join(dir, "env.toml")
	if err := os.WriteFile(fromEnv, []byte("[db]\ntype=\"sqlite\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(config.EnvConfigFile, fromEnv)
	if got := resolveConfigFile(explicit); strings.Compare(got, fromEnv) != 0 {
		t.Fatalf("GOPANEL_CONFIG 应优先于 --config：got %s", got)
	}
	t.Setenv(config.EnvConfigFile, "")
	if got := resolveConfigFile(explicit); strings.Compare(got, explicit) != 0 {
		t.Fatalf("--config 应生效：got %s", got)
	}
	// 传目录自动补默认文件名
	if got := resolveConfigFile(dir); strings.Compare(got, filepath.Join(dir, filepath.Base(config.DefaultConfigFile))) != 0 {
		t.Fatalf("目录应补默认文件名：got %s", got)
	}
}

// TestAnchorSQLitePath 相对路径按可执行文件目录重锚，绝对/已存在路径不动。
func TestAnchorSQLitePath(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "existing.db")
	if err := os.WriteFile(existing, []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{DB: config.DB{Type: "sqlite", Database: "data/test.db"}}
	anchorSQLitePath(cfg)
	if !filepath.IsAbs(cfg.DB.Database) {
		t.Fatalf("相对路径未重锚: %s", cfg.DB.Database)
	}

	cfg = &config.Config{DB: config.DB{Type: "sqlite", Database: existing}}
	anchorSQLitePath(cfg)
	if strings.Compare(cfg.DB.Database, existing) != 0 {
		t.Fatalf("已存在路径不应改写: %s", cfg.DB.Database)
	}

	cfg = &config.Config{DB: config.DB{Type: "mysql", Database: "data/test.db"}}
	anchorSQLitePath(cfg)
	if strings.Compare(cfg.DB.Database, "data/test.db") != 0 {
		t.Fatalf("非 sqlite 不应重锚: %s", cfg.DB.Database)
	}
}

// TestParsePermissions 命令行权限规格的合并与拒绝路径。
func TestParsePermissions(t *testing.T) {
	if _, err := parsePermissions(nil); err == nil {
		t.Fatal(`未指定权限应报错`)
	}
	if _, err := parsePermissions([]string{`dashboard`}); err == nil {
		t.Fatal(`缺少冒号的规格应报错`)
	}
	if _, err := parsePermissions([]string{`user:read`}); err == nil {
		t.Fatal(`管理资源应报错`)
	}
	got, err := parsePermissions([]string{`manager/container:write`, `manager/container:read`})
	if err != nil {
		t.Fatalf(`合法权限不应报错: %v`, err)
	}
	if len(got) != 1 || strings.Compare(got[0].Resource, `manager/container`) != 0 || len(got[0].Actions) != 2 {
		t.Fatalf(`权限合并结果不符: %+v`, got)
	}
	if text := formatPermissions(got); strings.Compare(text, `manager/container:read,write`) != 0 {
		t.Fatalf(`权限文本不符: %s`, text)
	}
}
