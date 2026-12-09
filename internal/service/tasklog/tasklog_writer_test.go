package tasklog

import (
	"strings"
	"sync"
	"testing"
)

// 常驻写入器：追加语义 / 换行补齐 / 关闭幂等 / 并发不丢行。

func TestWriterAppendAndClose(t *testing.T) {
	newTestDir(t)
	w, err := OpenWriter(`writer-task`, `docker`)
	if err != nil {
		t.Fatalf(`打开写入器失败: %v`, err)
	}
	if !w.Write("first\n") {
		t.Fatal(`写入应成功`)
	}
	// 不以换行结尾时补一个：下一条日志不能被拼到同一行
	if !w.Write("second") {
		t.Fatal(`写入应成功`)
	}
	if !w.Write("third\n") {
		t.Fatal(`写入应成功`)
	}
	// 关闭后写入静默失败，且重复关闭不 panic
	w.Close()
	if w.Write("after-close\n") {
		t.Fatal(`关闭后写入应失败`)
	}
	w.Close()

	got := Read(`writer-task`, `docker`, 0)
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	if len(lines) != 3 || strings.Compare(lines[0], "first") != 0 || strings.Compare(lines[1], "second") != 0 || strings.Compare(lines[2], "third") != 0 {
		t.Fatalf(`追加与换行补齐不符: %q`, got)
	}
}

// TestWriterConcurrent 并发写入：句柄层串行化，不丢行不穿插
func TestWriterConcurrent(t *testing.T) {
	newTestDir(t)
	w, err := OpenWriter(`concurrent-writer`, `app`)
	if err != nil {
		t.Fatalf(`打开写入器失败: %v`, err)
	}
	var wg sync.WaitGroup
	const goroutines, perGoroutine = 8, 25
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < perGoroutine; i++ {
				w.Write(`xxxxxxxxxxxxxxx` + "\n")
			}
		}()
	}
	wg.Wait()
	w.Close()
	got := Read(`concurrent-writer`, `app`, 0)
	if n := strings.Count(got, "xxxxxxxxxxxxxxx"); n != goroutines*perGoroutine {
		t.Fatalf(`并发写入丢行: 期望 %d 行，实际 %d`, goroutines*perGoroutine, n)
	}
}

// TestWriterNilSafe 零值 / nil 写入器必须安全（调用方不做判空）
func TestWriterNilSafe(t *testing.T) {
	var w *Writer
	if w.Write("x") {
		t.Fatal(`nil 写入器应返回 false`)
	}
	if !w.Broken() {
		t.Fatal(`nil 写入器应视为已损坏`)
	}
	w.Close() // 不应 panic
}
