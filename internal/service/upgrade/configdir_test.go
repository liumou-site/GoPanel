// configdir_test.go 面板配置目录默认落点测试。
package upgrade

import (
	"os"
	"path/filepath"
	"testing"
)

// TestConfigDirDefaultEtc 配置目录默认收敛到 /etc/gopanel：
// 目录可创建（root / 已存在）时必须返回 /etc/gopanel。
// 显式环境变量 GOPANEL_CONF_DIR 始终优先。
func TestConfigDirDefaultEtc(t *testing.T) {
	t.Setenv(`GOPANEL_CONF_DIR`, ``)
	if dir := ConfigDir(); dir != `/etc/gopanel` {
		t.Fatalf("/etc/gopanel 可创建时应为默认配置目录，实际 %s", dir)
	}
}

// TestConfigDirEnvOverride 显式环境变量优先于默认值
func TestConfigDirEnvOverride(t *testing.T) {
	t.Setenv(`GOPANEL_CONF_DIR`, `/tmp/gopanel-test-conf`)
	if dir := ConfigDir(); dir != `/tmp/gopanel-test-conf` {
		t.Fatalf("环境变量应优先，实际 %s", dir)
	}
}

// TestConfigDirNoFallback 默认目录不可创建（父路径是普通文件，模拟只读 /etc）
// 时**不回退**相对路径：仍返回默认目录，创建留给写操作显式报错，
// 避免状态文件落点随工作目录漂移。
func TestConfigDirNoFallback(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), `file`)
	if err := os.WriteFile(blocker, []byte(`x`), 0o644); err != nil {
		t.Fatal(err)
	}
	origin := defaultConfigDir
	defaultConfigDir = filepath.Join(blocker, `gopanel`)
	t.Cleanup(func() { defaultConfigDir = origin })

	if dir := ConfigDir(); dir != defaultConfigDir {
		t.Fatalf("目录不可创建时应仍返回默认目录（不回退），实际 %s", dir)
	}
}
