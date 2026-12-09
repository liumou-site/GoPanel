// pathguard_test.go 路径围栏：词法逃逸、符号链接逃逸、受控目录解析与配置注入。
package pathguard

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// withRoots 注入临时受控目录（名称 -> 路径），测试结束自动清空。
func withRoots(t *testing.T, entries map[string]string) map[string]string {
	t.Helper()
	abs := make(map[string]string, len(entries))
	for name, dir := range entries {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("准备目录失败: %v", err)
		}
		abs[name] = dir
	}
	Configure(abs)
	t.Cleanup(func() { Configure(map[string]string{}) })
	return abs
}

// 相对子路径正常拼接；../ 逃逸与绝对形态越界一律拒绝。
func TestOpenRejectsEscape(t *testing.T) {
	if strings.Compare(runtime.GOOS, "windows") == 0 {
		t.Skip("依赖 POSIX 绝对路径与符号链接语义（目标环境 Linux），Windows 下跳过")
	}
	root := t.TempDir()
	dirs := withRoots(t, map[string]string{DirConfig: root})
	got, err := Open(dirs[DirConfig], `conf/app.conf`)
	if err != nil || strings.Compare(got, filepath.Join(root, `conf`, `app.conf`)) != 0 {
		t.Fatalf("合法子路径应拼接成功: %q, %v", got, err)
	}
	for _, sub := range []string{`../escape`, `a/../../b`, `/etc/passwd`, `/tmp`, `..`} {
		if _, err := Open(dirs[DirConfig], sub); err == nil {
			t.Errorf("Open(%q) 应拒绝越界", sub)
		}
	}
	// 绝对形态落在 root 之内时等价于相对形态
	if got, err := Open(dirs[DirConfig], filepath.Join(root, `conf`)); err != nil || strings.Compare(got, filepath.Join(root, `conf`)) != 0 {
		t.Fatalf("root 内绝对路径应放行: %q, %v", got, err)
	}
}

// 符号链接指向 root 之外时必须拒绝（词法检查挡不住）。
func TestResolveExistingRejectsSymlinkEscape(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, `root`)
	outside := filepath.Join(base, `outside`)
	dirs := withRoots(t, map[string]string{DirData: root})
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatalf("准备目录失败: %v", err)
	}
	secret := filepath.Join(outside, `secret.txt`)
	if err := os.WriteFile(secret, []byte(`s`), 0o600); err != nil {
		t.Fatalf("准备文件失败: %v", err)
	}
	link := filepath.Join(root, `link.txt`)
	if err := os.Symlink(secret, link); err != nil {
		t.Skipf("创建符号链接失败（可能无权限）: %v", err)
	}
	if _, err := ResolveExisting(dirs[DirData], `link.txt`); err == nil {
		t.Fatal("指向 root 之外的符号链接应被拒绝")
	}
	// root 内的普通文件放行
	inside := filepath.Join(root, `ok.txt`)
	if err := os.WriteFile(inside, []byte(`k`), 0o600); err != nil {
		t.Fatalf("准备文件失败: %v", err)
	}
	if got, err := ResolveExisting(dirs[DirData], `ok.txt`); err != nil || strings.Compare(got, inside) != 0 {
		t.Fatalf("root 内文件应放行: %q, %v", got, err)
	}
}

// 待创建路径穿透父目录符号链接：父目录逃逸到 root 之外时写入必须拒绝。
func TestResolveParentRejectsSymlinkDirEscape(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, `root`)
	outside := filepath.Join(base, `outside`)
	dirs := withRoots(t, map[string]string{DirData: root})
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatalf("准备目录失败: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(root, `esc`)); err != nil {
		t.Skipf("创建符号链接失败（可能无权限）: %v", err)
	}
	if _, err := ResolveParent(dirs[DirData], `esc/new.txt`); err == nil {
		t.Fatal("父目录符号链接逃逸时写入应被拒绝")
	}
	// root 内的新文件路径放行
	if _, err := ResolveParent(dirs[DirData], `sub/new.txt`); err != nil {
		t.Fatalf("root 内新文件路径应放行: %v", err)
	}
}

// Dir 返回注入的绝对路径；未注入时按可执行文件位置兜底（非空且绝对）。
func TestDirFallback(t *testing.T) {
	Configure(map[string]string{})
	dir := Dir(DirConfig)
	if strings.Compare(dir, ``) == 0 || !filepath.IsAbs(dir) {
		t.Fatalf("未注入时 Dir(%q) = %q，应为绝对路径", DirConfig, dir)
	}
	root := t.TempDir()
	withRoots(t, map[string]string{DirConfig: root})
	if got := Dir(DirConfig); strings.Compare(got, root) != 0 {
		t.Fatalf("Dir(%q) = %q, want %q", DirConfig, got, root)
	}
	if got := Dir(`不存在`); strings.Compare(got, ``) == 0 || !filepath.IsAbs(got) {
		t.Fatalf("未知目录名应兜底为绝对路径: %q", got)
	}
}

// Within 判定落在受控目录内（含 root 自身与子路径），之外为 false。
func TestWithin(t *testing.T) {
	root := t.TempDir()
	dirs := withRoots(t, map[string]string{DirData: root})
	if !Within(dirs[DirData]) {
		t.Fatal("受控目录自身应判定为 within")
	}
	if !Within(filepath.Join(root, `a`, `b`)) {
		t.Fatal("受控目录子路径应判定为 within")
	}
	if Within(t.TempDir()) {
		t.Fatal("受控目录之外应判定为非 within")
	}
}

// Roots 返回副本，调用方修改不影响内部状态。
func TestRootsCopy(t *testing.T) {
	root := t.TempDir()
	withRoots(t, map[string]string{DirData: root})
	got := Roots()
	got[DirData] = `/tmp`
	if strings.Compare(Dir(DirData), root) != 0 {
		t.Fatal("Roots 返回值应为副本")
	}
	if !strings.HasPrefix(Dir(DirData), root) {
		t.Fatalf("内部状态被外部修改: %q", Dir(DirData))
	}
}
