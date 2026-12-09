package imageexport

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestValidateDirRejectsRelative(t *testing.T) {
	if _, err := validateDir(`relative/path`); err == nil {
		t.Fatal(`相对路径应被拒绝`)
	}
}

func TestValidateDirCreatesAndProbes(t *testing.T) {
	dir := filepath.Join(t.TempDir(), `nested`, `images`)
	got, err := validateDir(dir)
	if err != nil {
		t.Fatalf(`validateDir: %v`, err)
	}
	if strings.Compare(got, filepath.Clean(dir)) != 0 {
		t.Fatalf(`got %q want %q`, got, filepath.Clean(dir))
	}
	if info, err := os.Stat(dir); err != nil || info.IsDir() == false {
		t.Fatalf(`目录未创建或类型错误: %v`, err)
	}
}

func TestCleanupDirOnlyManagedExpired(t *testing.T) {
	dir := t.TempDir()
	expired := filepath.Join(dir, `11111111-1111-4111-8111-111111111111.tar`)
	foreign := filepath.Join(dir, `keep.tar`)
	fresh := filepath.Join(dir, `22222222-2222-4222-8222-222222222222.tar`)
	for _, path := range []string{expired, foreign, fresh} {
		if err := os.WriteFile(path, []byte(`x`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(expired, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(foreign, old, old); err != nil {
		t.Fatal(err)
	}
	if removed := cleanupDir(dir, time.Now().Add(-24*time.Hour)); removed != 1 {
		t.Fatalf(`removed=%d want 1`, removed)
	}
	if _, err := os.Stat(expired); !os.IsNotExist(err) {
		t.Fatal(`过期任务产物应被删除`)
	}
	for _, path := range []string{foreign, fresh} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf(`不应删除 %s: %v`, filepath.Base(path), err)
		}
	}
}

func TestFinalizeReadOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), `archive.tar`)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte(`tar-content`)); err != nil {
		t.Fatal(err)
	}
	if err := Finalize(f, path); err != nil {
		t.Fatalf(`Finalize: %v`, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o400 {
		t.Fatalf(`perm=%o want 400`, info.Mode().Perm())
	}
	raw, err := os.ReadFile(path) // #nosec G304 -- 测试自制文件
	if err != nil || strings.Compare(string(raw), `tar-content`) != 0 {
		t.Fatalf(`只读文件内容异常: %v`, err)
	}
}
