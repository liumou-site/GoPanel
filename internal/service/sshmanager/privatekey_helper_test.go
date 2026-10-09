// privatekey_helper_test.go 私钥测试共用脚手架：把目标用户 root 的 ~/.ssh
// 隔离到临时目录，避免测试碰真实系统用户环境。
package sshmanager

import (
	"os"
	"path/filepath"
	"testing"
)

// newTestService 构造以临时目录为 resolveRoot 的 Service，
// 并写入 etc/passwd 使 targetUser("root") 解析到临时目录内的 /root。
func newTestService(t *testing.T) *Service {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "etc"), 0o755); err != nil {
		t.Fatalf("创建临时 etc 失败: %v", err)
	}
	passwd := "root:x:0:0:root:/root:/bin/bash\n"
	if err := os.WriteFile(filepath.Join(root, "etc", "passwd"), []byte(passwd), 0o644); err != nil {
		t.Fatalf("写入临时 passwd 失败: %v", err)
	}
	return &Service{resolveRoot: root, Timeout: defaultTimeout}
}
