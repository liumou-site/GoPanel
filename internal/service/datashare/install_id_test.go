// install_id_test.go 安装 ID：生成、持久化与读取口径。
package datashare

import (
	"os"
	"path/filepath"
	"testing"
)

// TestInstallIDPersisted 首次生成后落盘，二次读取返回同一 ID。
func TestInstallIDPersisted(t *testing.T) {
	dir := t.TempDir()
	// 清掉包级缓存，避免同进程内前面的用例影响本用例
	resetInstallID()
	first := InstallID(dir)
	if len(first) != 32 {
		t.Fatalf("安装 ID 应为 32 位十六进制，实际 %q", first)
	}
	if _, err := os.Stat(filepath.Join(dir, InstallIDFile)); err != nil {
		t.Fatalf("安装 ID 未落盘: %v", err)
	}
	resetInstallID()
	if second := InstallID(dir); second != first {
		t.Fatalf("同一目录应返回同一安装 ID：%q != %q", second, first)
	}
}

// TestInstallIDCorruptedFallsBack 损坏的 ID 文件视为无效并重新生成。
func TestInstallIDCorruptedFallsBack(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, InstallIDFile), []byte("not-a-valid-id!!"), 0o600); err != nil {
		t.Fatalf("写入损坏文件失败: %v", err)
	}
	resetInstallID()
	id := InstallID(dir)
	if len(id) != 32 {
		t.Fatalf("损坏文件应触发重新生成，实际 %q", id)
	}
}

// resetInstallID 清空包级缓存（测试专用）。
func resetInstallID() {
	installMu.Lock()
	installVal = ``
	installMu.Unlock()
}
