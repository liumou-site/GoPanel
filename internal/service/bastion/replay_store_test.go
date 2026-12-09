package bastion

import (
	"io"
	"strings"
	"testing"
	"time"
)

func TestLocalReplayStoreRoundtrip(t *testing.T) {
	store := NewLocalReplayStore(t.TempDir())
	at := time.Date(2026, 9, 22, 10, 30, 0, 0, time.UTC)

	w, rel, err := store.Create("abc123", at)
	if err != nil {
		t.Fatalf("创建录制文件失败: %v", err)
	}
	if strings.Compare(rel, "2026-09-22/abc123.cast") != 0 {
		t.Fatalf("相对路径应按日期分层: %q", rel)
	}
	if _, err := w.Write([]byte("payload")); err != nil {
		t.Fatalf("写入失败: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("关闭失败: %v", err)
	}

	// 读取内容后必须关闭句柄（Windows 上未关闭的文件无法删除）
	body, err := readReplay(store, rel)
	if err != nil || strings.Compare(string(body), "payload") != 0 {
		t.Fatalf("读取内容不正确: %q err=%v", body, err)
	}

	if err := store.Delete(rel); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if _, err := store.Open(rel); err == nil {
		t.Fatal("删除后不应再打开")
	}
	if err := store.Delete(rel); err != nil {
		t.Fatalf("重复删除应成功: %v", err)
	}
	if strings.Compare(store.Root(), ``) == 0 {
		t.Fatal("根目录不应为空")
	}
}

func TestLocalReplayStoreRejectsUnsafePaths(t *testing.T) {
	store := NewLocalReplayStore(t.TempDir())
	bad := []string{
		"", "../escape.cast", "2026-09-22/../../etc/passwd",
		"/etc/passwd", "a//b.cast", "./x.cast",
	}
	for _, rel := range bad {
		if _, err := store.Open(rel); err == nil {
			t.Fatalf("应拒绝非法路径: %q", rel)
		}
		if err := store.Delete(rel); err == nil {
			t.Fatalf("删除也应拒绝非法路径: %q", rel)
		}
	}
	// 非法会话号不应落盘
	for _, id := range []string{"", "a/b", "..", "a b", "a:b"} {
		if _, _, err := store.Create(id, time.Now()); err == nil {
			t.Fatalf("应拒绝非法会话号: %q", id)
		}
	}
	// 根目录未配置时明确报错
	empty := NewLocalReplayStore("")
	if _, _, err := empty.Create("a", time.Now()); err == nil {
		t.Fatal("未配置根目录应报错")
	}
	if _, err := empty.Open("2026-09-22/a.cast"); err == nil {
		t.Fatal("未配置根目录时打开应报错")
	}
}

func TestReplayStoreInstanceSwitch(t *testing.T) {
	current := ReplayStoreInstance()
	if current == nil {
		t.Fatal("全局录制存储不应为空")
	}
	tmp := NewLocalReplayStore(t.TempDir())
	SetReplayStore(tmp)
	if ReplayStoreInstance() != tmp {
		t.Fatal("替换后应返回新实例")
	}
	SetReplayStore(nil) // nil 应被忽略
	if ReplayStoreInstance() != tmp {
		t.Fatal("nil 不应覆盖现有实例")
	}
	SetReplayStore(current)
}

func TestSafeSessionFileName(t *testing.T) {
	name, err := safeSessionFileName("AbC-123_x")
	if err != nil || strings.Compare(name, "AbC-123_x.cast") != 0 {
		t.Fatalf("合法会话号应生成 .cast 文件名: %q err=%v", name, err)
	}
	if _, err := safeSessionFileName(`  `); err == nil {
		t.Fatal("空白会话号应报错")
	}
	if _, err := safeSessionFileName(strings.Repeat("a", 3) + "/x"); err == nil {
		t.Fatal("含分隔符的会话号应报错")
	}
}

// readReplay 打开并读完录制文件（内部关闭句柄）。
func readReplay(store *LocalReplayStore, rel string) ([]byte, error) {
	rc, err := store.Open(rel)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	return io.ReadAll(rc)
}
