// dir_whitelist_test.go 目录备份 / 还原目标的白名单校验。
package backup

import (
	"os"
	"path/filepath"
	"testing"
)

// TestValidateDirRestoreTarget 包内清单里的还原路径必须先过白名单。
func TestValidateDirRestoreTarget(t *testing.T) {
	// 白名单根 = 面板工作目录（cwd），临时目录下造一个子目录当合法目标
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(cwd, `testdata_dir_restore`)
	if err = os.MkdirAll(inside, 0o750); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(inside) }()
	if _, err = validateDirRestoreTarget(inside); err != nil {
		t.Fatalf("白名单内路径应通过: %v", err)
	}
	// 目录不存在也要放行（还原前原目录可能已被删除）
	if _, err = validateDirRestoreTarget(filepath.Join(inside, `gone`)); err != nil {
		t.Errorf("白名单内不存在的路径应通过: %v", err)
	}
	for _, raw := range []string{`/etc/passwd`, `/`, ``, `../../etc`} {
		if _, err = validateDirRestoreTarget(raw); err == nil {
			t.Errorf("validateDirRestoreTarget(%q) 应被拒绝", raw)
		}
	}
}
