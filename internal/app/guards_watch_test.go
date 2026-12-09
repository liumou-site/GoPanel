package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	sshs "cnb.cool/liumou178/GoPanel/internal/service/ssh"
)

// writeConfig 写一份临时配置文件。
func writeConfig(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("写配置文件失败: %v", err)
	}
}

// currentAllowIPs 当前生效的终端白名单条目。
func currentAllowIPs(t *testing.T) []string {
	t.Helper()
	entries, _, _ := sshs.TerminalAllowSnapshot()
	return entries
}

// TestReloadWhitelistGuards 热加载：改配置文件后白名单立即替换；
// 配置非法时保留旧值（避免一次笔误把管理员锁在门外）。
func TestReloadWhitelistGuards(t *testing.T) {
	t.Cleanup(func() { _ = sshs.SetTerminalAllowList(nil, ``) })
	path := filepath.Join(t.TempDir(), "config.toml")

	writeConfig(t, path, "[terminal]\nallow_ips = [\"10.0.0.0/8\"]\n")
	reloadWhitelistGuards(path)
	entries := currentAllowIPs(t)
	if len(entries) != 1 || strings.Compare(entries[0], `10.0.0.0/8`) != 0 {
		t.Fatalf("首次加载应生效，实际 %v", entries)
	}

	// 改成另一条合法值：无需重启即替换
	writeConfig(t, path, "[terminal]\nallow_ips = [\"192.168.1.0/24\"]\n")
	reloadWhitelistGuards(path)
	entries = currentAllowIPs(t)
	if len(entries) != 1 || strings.Compare(entries[0], `192.168.1.0/24`) != 0 {
		t.Fatalf("改配置后应替换为最新值，实际 %v", entries)
	}

	// 非法条目：config.Load 校验失败 → 继续沿用上一条，而不是清空成 fail-closed
	writeConfig(t, path, "[terminal]\nallow_ips = [\"not-an-ip\"]\n")
	reloadWhitelistGuards(path)
	entries = currentAllowIPs(t)
	if len(entries) != 1 || strings.Compare(entries[0], `192.168.1.0/24`) != 0 {
		t.Fatalf("非法配置应保留旧值，实际 %v", entries)
	}
}

// TestStatSignatureDetectsChange 指纹能识别 size 变化（同一秒内写两次也能发现）。
func TestStatSignatureDetectsChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	writeConfig(t, path, "[terminal]\nallow_ips = []\n")
	first := statSignature(path)
	writeConfig(t, path, "[terminal]\nallow_ips = [\"10.0.0.1\"]\n")
	second := statSignature(path)
	if first == second {
		t.Fatal("配置内容变化后指纹应不同")
	}
	if first.size == second.size {
		t.Fatalf("两条配置长度应不同（fingerprint 依赖 size 兜底）：%d vs %d", first.size, second.size)
	}
}
