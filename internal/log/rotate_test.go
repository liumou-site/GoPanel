package logger

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// 超过单文件上限后轮转并继续写入：当前文件保留最新内容，旧内容进备份，零写入失败
func TestRotatingWriterRotatesAndKeepsWriting(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, `gopanel.log`)

	const maxBytes = 100
	w, err := NewRotatingFileWriter(path, maxBytes)
	if err != nil {
		t.Fatalf("创建轮转写入器失败: %v", err)
	}
	defer w.Close()

	const lines = 6
	for i := 0; i < lines; i++ {
		// 每行 61 字节：首行不触顶，其后每行写入前都会触发轮转
		line := fmt.Sprintf("L%d-%s\n", i, strings.Repeat(`x`, 58))
		if n, err := w.Write([]byte(line)); err != nil || n != len(line) {
			t.Fatalf("第 %d 行写入失败（轮转不应停止写入）: n=%d err=%v", i, n, err)
		}
	}
	if err := w.Sync(); err != nil {
		t.Fatalf("落盘失败: %v", err)
	}

	// 当前文件必须仍可写且包含最新一行
	current := readFileOrFail(t, path)
	if !strings.Contains(current, fmt.Sprintf("L%d-", lines-1)) {
		t.Fatalf("轮转后当前文件应包含最新日志行，实际内容: %s", current)
	}

	// 备份文件：每行一次轮转（同秒内多次），备份名不能互相覆盖
	backups, err := filepath.Glob(path + `.*.log`)
	if err != nil {
		t.Fatalf("枚举备份失败: %v", err)
	}
	if len(backups) < lines-1 {
		t.Fatalf("同秒连续轮转应产生 %d 个不重名备份，实际 %d: %v", lines-1, len(backups), backups)
	}

	// 零丢失：当前文件 + 全部备份拼起来应包含每一行
	all := current
	for _, b := range backups {
		all += readFileOrFail(t, b)
	}
	for i := 0; i < lines; i++ {
		if !strings.Contains(all, fmt.Sprintf("L%d-", i)) {
			t.Fatalf("轮转后丢失第 %d 行日志", i)
		}
	}
}

// 轮转后新文件继续接收后续多行写入（大小计数重置正确）
func TestRotatingWriterNewFileCountsSizeFromZero(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, `app.log`)
	w, err := NewRotatingFileWriter(path, 80)
	if err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	defer w.Close()

	first := []byte(strings.Repeat("a", 70) + "\n")
	second := []byte(strings.Repeat("b", 10) + "\n")
	third := []byte(strings.Repeat("c", 10) + "\n")
	if _, err := w.Write(first); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(second); err != nil { // 70+11>80 → 轮转，写入新文件
		t.Fatal(err)
	}
	if _, err := w.Write(third); err != nil { // 11+11<=80 → 同一新文件追加，不再轮转
		t.Fatal(err)
	}
	w.Sync()

	current := readFileOrFail(t, path)
	if !strings.Contains(current, "bbbb") || !strings.Contains(current, "cccc") {
		t.Fatalf("轮转后新文件应连续接收后续写入，实际内容: %s", current)
	}
	backups, _ := filepath.Glob(path + `.*.log`)
	if len(backups) != 1 {
		t.Fatalf("应仅轮转一次，实际备份数 %d: %v", len(backups), backups)
	}
}
