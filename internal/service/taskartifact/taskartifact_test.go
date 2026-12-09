package taskartifact

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// 任务产物：命名 / 创建 / 存在性 / 删除 / 过期回收。

func TestPathStaysInDir(t *testing.T) {
	if strings.Compare(runtime.GOOS, "windows") == 0 {
		t.Skip("断言 POSIX 路径输出形态（目标环境 Linux），Windows 下跳过")
	}
	// 恶意输入必须被压平成产物目录下的单层文件名
	for _, tc := range []struct{ id, typ, ext string }{
		{`../../etc/passwd`, `data`, `zip`},
		{`a/b`, `..`, `../x`},
		{``, ``, ``},
		{`id`, `data`, `zip`},
	} {
		p := Path(tc.id, tc.typ, tc.ext)
		if strings.Compare(filepath.Dir(p), DirName) != 0 {
			t.Fatalf("Path(%q,%q,%q)=%q 不在 %q 下", tc.id, tc.typ, tc.ext, p, DirName)
		}
		if strings.Compare(filepath.Base(p), filepath.Base(filepath.Clean(p))) != 0 {
			t.Fatalf("Path(%q,%q,%q)=%q 不是单层文件名", tc.id, tc.typ, tc.ext, p)
		}
	}
}

func TestCreateExistsRemove(t *testing.T) {
	SetDir(t.TempDir())
	t.Cleanup(func() { SetDir(``) })
	id, typ, ext := `task-1`, `data`, `zip`
	if Exists(id, typ, ext) {
		t.Fatal("产物尚未创建，不应存在")
	}
	f, err := Create(id, typ, ext)
	if err != nil {
		t.Fatalf("创建产物失败: %v", err)
	}
	if _, err := f.Write([]byte(`payload`)); err != nil {
		t.Fatalf("写入失败: %v", err)
	}
	_ = f.Close()
	if !Exists(id, typ, ext) {
		t.Fatal("产物应存在")
	}
	body, err := os.ReadFile(Path(id, typ, ext))
	if err != nil || strings.Compare(string(body), `payload`) != 0 {
		t.Fatalf("产物内容不符: %q %v", string(body), err)
	}
	if err := Remove(id, typ, ext); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if err := Remove(id, typ, ext); err != nil {
		t.Fatalf("重复删除不应报错: %v", err)
	}
	if Exists(id, typ, ext) {
		t.Fatal("产物应已删除")
	}
}

func TestCleanupRemovesOnlyExpired(t *testing.T) {
	dir := t.TempDir()
	SetDir(dir)
	t.Cleanup(func() { SetDir(``) })

	fresh, err := Create(`fresh`, `data`, `zip`)
	if err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	_ = fresh.Close()
	stale, err := Create(`stale`, `data`, `zip`)
	if err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	_ = stale.Close()
	// 把 stale 的修改时间推到保留期之外
	old := time.Now().Add(-2 * MaxAge)
	if err := os.Chtimes(Path(`stale`, `data`, `zip`), old, old); err != nil {
		t.Fatalf("设置修改时间失败: %v", err)
	}
	// 非产物文件（如子目录）不应被清理
	if err := os.MkdirAll(filepath.Join(dir, `subdir`), 0o750); err != nil {
		t.Fatalf("建子目录失败: %v", err)
	}

	if removed := Cleanup(); removed != 1 {
		t.Fatalf("应回收 1 份过期产物，实际 %d", removed)
	}
	if !Exists(`fresh`, `data`, `zip`) {
		t.Fatal("未过期产物应保留")
	}
	if Exists(`stale`, `data`, `zip`) {
		t.Fatal("过期产物应被回收")
	}
	if _, err := os.Stat(filepath.Join(dir, `subdir`)); err != nil {
		t.Fatal("子目录不应被回收")
	}
}

func TestSanitizeNeverEmpty(t *testing.T) {
	for _, s := range []string{``, `..`, `///`, `   `, `\x00`} {
		if got := sanitize(s); strings.Compare(got, ``) == 0 {
			t.Fatalf("sanitize(%q) 不应为空串", s)
		}
	}
	if got := sanitize(`a/b`); strings.ContainsAny(got, `/\`) {
		t.Fatalf("sanitize 结果仍含路径分隔符: %q", got)
	}
}
