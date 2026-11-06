package logger

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 超过单文件上限后轮转并继续写入：当前文件保留最新内容，旧内容进 .old 备份，零写入失败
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

	// 轮转策略：仅保留「当前 + .old」两个文件
	backup := readFileOrFail(t, path+`.old`)
	if strings.Contains(backup, fmt.Sprintf("L%d-", lines-1)) {
		t.Fatalf(".old 备份不应包含最新一行（它属于当前文件），实际内容: %s", backup)
	}

	// 目录里不允许出现第三个文件（时间戳备份应被清理，不再产生）
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读取日志目录失败: %v", err)
	}
	if got := len(entries); got != 2 {
		names := make([]string, 0, got)
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("轮转后目录应仅有当前日志与 .old 备份两个文件，实际 %d 个: %v", got, names)
	}
}

// 连续两次轮转：第二次轮转应删除第一个 .old 备份再让位（最多保留 2 个文件）
func TestRotatingWriterReplacesOldBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, `gopanel.log`)
	w, err := NewRotatingFileWriter(path, 80)
	if err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	defer w.Close()

	line := func(tag string) []byte { return []byte(strings.Repeat(tag, 70) + "\n") }
	if _, err := w.Write(line("a")); err != nil { // 触顶 → 第一次轮转
		t.Fatal(err)
	}
	if _, err := w.Write(line("b")); err != nil {
		t.Fatal(err)
	}
	if err := w.Sync(); err != nil {
		t.Fatal(err)
	}
	firstOld := readFileOrFail(t, path+`.old`)
	if !strings.Contains(firstOld, "aaa") {
		t.Fatalf("第一次轮转后 .old 应包含 a 段内容，实际: %s", firstOld)
	}

	if _, err := w.Write(line("c")); err != nil { // 再次触顶 → 第二次轮转
		t.Fatal(err)
	}
	if err := w.Sync(); err != nil {
		t.Fatal(err)
	}
	secondOld := readFileOrFail(t, path+`.old`)
	if strings.Contains(secondOld, "aaa") || !strings.Contains(secondOld, "bbb") {
		t.Fatalf("第二次轮转应删除旧 .old 并让当前文件（b 段）成为新备份，实际: %s", secondOld)
	}
	current := readFileOrFail(t, path)
	if !strings.Contains(current, "ccc") {
		t.Fatalf("第二次轮转后当前文件应包含 c 段内容，实际: %s", current)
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
	backup := readFileOrFail(t, path+`.old`)
	if !strings.Contains(backup, "aaaa") {
		t.Fatalf("轮转备份应包含轮转前的内容，实际: %s", backup)
	}
}

// 创建写入器时清理旧轮转策略遗留的时间戳备份，目录回到「当前 + .old」两个文件
func TestNewRotatingWriterRemovesLegacyTimestampBackups(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, `gopanel.log`)
	legacy := []string{
		path + `.20260101-120000.log`,
		path + `.20260101-120001-1.log`,
	}
	for _, name := range legacy {
		if err := os.WriteFile(name, []byte("old-rotation\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	w, err := NewRotatingFileWriter(path, 100)
	if err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	defer w.Close()

	for _, name := range legacy {
		if _, err := os.Stat(name); !os.IsNotExist(err) {
			t.Fatalf("旧时间戳备份应被清理: %s", name)
		}
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("当前日志文件不应被误删: %v", err)
	}
}
