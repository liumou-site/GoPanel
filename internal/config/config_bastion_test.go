// config_bastion_test.go 堡垒机功能开关默认值、配置文件与环境变量优先级。
package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBastionConfigDefaultAndFileSwitch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, `config.toml`)
	if err := os.WriteFile(path, []byte("[server]\nport = 12395\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf(`Load 失败: %v`, err)
	}
	if cfg.Bastion.Enabled {
		t.Fatal(`未配置 [bastion] 时默认应关闭`)
	}
	if err := os.WriteFile(path, []byte("[bastion]\nenabled = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load(path)
	if err != nil {
		t.Fatalf(`Load 失败: %v`, err)
	}
	if !cfg.Bastion.Enabled {
		t.Fatal(`配置文件开启 [bastion] enabled = true 后应启用`)
	}
	t.Setenv(EnvBastionEnabled, "false")
	cfg, err = Load(path)
	if err != nil {
		t.Fatalf(`Load 失败: %v`, err)
	}
	if cfg.Bastion.Enabled {
		t.Fatal(`环境变量 GOPANEL_BASTION_ENABLED=false 应覆盖配置文件`)
	}
}
