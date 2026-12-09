// configdir_test.go 面板配置目录默认落点测试。
package upgrade

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestConfigDirDefaultEtc 配置目录固定 /etc/gopanel（与缺省配置文件同目录），
// 目录不存在就地创建；不读环境变量、不回退相对路径。
func TestConfigDirDefaultEtc(t *testing.T) {
	if dir := ConfigDir(); strings.Compare(dir, `/etc/gopanel`) != 0 {
		t.Fatalf("配置目录应固定为 /etc/gopanel，实际 %s", dir)
	}
}

// TestConfigDirNoFallback 默认目录不可创建（父路径是普通文件，模拟只读 /etc）
// 时**不回退**相对路径：仍返回默认目录，创建失败由写操作显式报错，
// 避免状态文件落点随工作目录漂移。
func TestConfigDirNoFallback(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), `file`)
	if err := os.WriteFile(blocker, []byte(`x`), 0o644); err != nil {
		t.Fatal(err)
	}
	origin := defaultConfigDir
	defaultConfigDir = filepath.Join(blocker, `gopanel`)
	t.Cleanup(func() { defaultConfigDir = origin })

	if dir := ConfigDir(); strings.Compare(dir, defaultConfigDir) != 0 {
		t.Fatalf("目录不可创建时应仍返回默认目录（不回退），实际 %s", dir)
	}
}
