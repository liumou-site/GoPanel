// cli_test.go 命令行入口与配置路径解析的单测。
package apikeycli

import (
	"os"
	"path/filepath"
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
	if got := resolveConfigFile(explicit); got != fromEnv {
		t.Fatalf("GOPANEL_CONFIG 应优先于 --config：got %s", got)
	}
	t.Setenv(config.EnvConfigFile, "")
	if got := resolveConfigFile(explicit); got != explicit {
		t.Fatalf("--config 应生效：got %s", got)
	}
	// 传目录自动补默认文件名
	if got := resolveConfigFile(dir); got != filepath.Join(dir, filepath.Base(config.DefaultConfigFile)) {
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
	if cfg.DB.Database != existing {
		t.Fatalf("已存在路径不应改写: %s", cfg.DB.Database)
	}

	cfg = &config.Config{DB: config.DB{Type: "mysql", Database: "data/test.db"}}
	anchorSQLitePath(cfg)
	if cfg.DB.Database != "data/test.db" {
		t.Fatalf("非 sqlite 不应重锚: %s", cfg.DB.Database)
	}
}
