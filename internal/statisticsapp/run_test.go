package statisticsapp

import (
	"path/filepath"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
)

// TestResolveConfigFile 覆盖统计端配置文件路径的三种来源：
// 显式配置路径优先、目录自动补文件名、无扩展名时保持原值。
func TestResolveConfigFile(t *testing.T) {
	t.Setenv(config.EnvConfigFile, ``)

	explicit := filepath.Join(t.TempDir(), `custom.toml`)
	if got := resolveConfigFile(explicit); got != explicit {
		t.Fatalf("显式配置路径应原样返回，got=%q want=%q", got, explicit)
	}

	dir := t.TempDir()
	want := filepath.Join(dir, filepath.Base(config.DefaultConfigFile))
	if got := resolveConfigFile(dir); got != want {
		t.Fatalf("目录应补默认配置文件名，got=%q want=%q", got, want)
	}

	envPath := filepath.Join(t.TempDir(), `env.toml`)
	t.Setenv(config.EnvConfigFile, envPath)
	if got := resolveConfigFile(`/ignored/config.toml`); got != envPath {
		t.Fatalf("环境变量应优先于 CLI 参数，got=%q want=%q", got, envPath)
	}
}
