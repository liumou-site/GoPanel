package bastion

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// nopWriteCloser 把 bytes.Buffer 适配为 io.WriteCloser。
type nopWriteCloser struct{ *bytes.Buffer }

func (nopWriteCloser) Close() error { return nil }

// lines 返回录制内容的各行（忽略结尾空行）。
func castLines(t *testing.T, raw string) []string {
	t.Helper()
	trimmed := strings.TrimRight(raw, "\n")
	if strings.Compare(trimmed, ``) == 0 {
		return nil
	}
	return strings.Split(trimmed, "\n")
}

func TestSessionRecorderWritesAsciinemaV2(t *testing.T) {
	buf := &bytes.Buffer{}
	rec, err := NewSessionRecorder(&recorderParams{Writer: nopWriteCloser{buf}, Path: "2026-09-22/abc.cast", Cols: 120, Rows: 40, Title: "root@web"})
	if err != nil {
		t.Fatalf("创建录制器失败: %v", err)
	}
	if strings.Compare(rec.Path(), "2026-09-22/abc.cast") != 0 {
		t.Fatalf("录制路径不正确: %q", rec.Path())
	}
	rec.WriteOutput([]byte("hello\n"))
	rec.WriteResize(100, 30)
	rec.WriteOutput(nil) // 空输出应忽略
	if err := rec.Close(); err != nil {
		t.Fatalf("关闭录制器失败: %v", err)
	}

	lines := castLines(t, buf.String())
	if len(lines) != 3 {
		t.Fatalf("应写入 1 行头 + 2 行事件，实际 %d 行: %q", len(lines), buf.String())
	}
	var header castHeader
	if err := json.Unmarshal([]byte(lines[0]), &header); err != nil {
		t.Fatalf("文件头应可解析: %v", err)
	}
	if header.Version != 2 || header.Width != 120 || header.Height != 40 || strings.Compare(header.Title, "root@web") != 0 {
		t.Fatalf("文件头内容不正确: %+v", header)
	}
	if header.Timestamp <= 0 || strings.Compare(header.Env[`TERM`], terminalType) != 0 {
		t.Fatalf("文件头应含时间戳与终端类型: %+v", header)
	}

	out := decodeEvent(t, lines[1])
	if out[1] != `o` || out[2] != "hello\n" {
		t.Fatalf("输出事件不正确: %+v", out)
	}
	if ts, ok := out[0].(float64); !ok || ts < 0 {
		t.Fatalf("输出事件应有非负相对时间: %+v", out)
	}
	resize := decodeEvent(t, lines[2])
	if resize[1] != `r` || resize[2] != "100x30" {
		t.Fatalf("窗口事件不正确: %+v", resize)
	}
	if rec.Size() <= 0 {
		t.Fatalf("录制大小应大于 0: %d", rec.Size())
	}
}

func TestSessionRecorderCloseIsIdempotent(t *testing.T) {
	buf := &bytes.Buffer{}
	rec, err := NewSessionRecorder(&recorderParams{Writer: nopWriteCloser{buf}, Path: "p", Cols: 80, Rows: 24})
	if err != nil {
		t.Fatalf("创建录制器失败: %v", err)
	}
	if err := rec.Close(); err != nil {
		t.Fatalf("首次关闭失败: %v", err)
	}
	sizeAfterClose := rec.Size()
	if err := rec.Close(); err != nil {
		t.Fatalf("重复关闭应幂等: %v", err)
	}
	rec.WriteOutput([]byte("late"))
	rec.WriteResize(90, 20)
	if rec.Size() != sizeAfterClose {
		t.Fatalf("关闭后不应再写入: %d -> %d", sizeAfterClose, rec.Size())
	}
}

func TestSessionRecorderNilAndDefaults(t *testing.T) {
	// 空写入器应报错
	if _, err := NewSessionRecorder(&recorderParams{Path: "p", Cols: 80, Rows: 24}); err == nil {
		t.Fatal("空写入器应创建失败")
	}
	// 非法尺寸回落到 80x24
	buf := &bytes.Buffer{}
	rec, err := NewSessionRecorder(&recorderParams{Writer: nopWriteCloser{buf}, Path: "p", Cols: 0, Rows: -1})
	if err != nil {
		t.Fatalf("创建录制器失败: %v", err)
	}
	// 录制器内部带缓冲：Close 前不落盘
	if buf.Len() != 0 {
		t.Fatalf("关闭前不应刷盘: %q", buf.String())
	}
	if err := rec.Close(); err != nil {
		t.Fatalf("关闭录制器失败: %v", err)
	}
	lines := castLines(t, buf.String())
	if len(lines) != 1 {
		t.Fatalf("应只写入 1 行文件头: %q", buf.String())
	}
	var header castHeader
	if err := json.Unmarshal([]byte(lines[0]), &header); err != nil {
		t.Fatalf("文件头应可解析: %v", err)
	}
	if header.Width != 80 || header.Height != 24 {
		t.Fatalf("非法尺寸应回落 80x24: %+v", header)
	}
	// nil 录制器的方法应安全
	var nilRec *SessionRecorder
	nilRec.WriteOutput([]byte("x"))
	nilRec.WriteResize(1, 1)
	if err := nilRec.Close(); err != nil {
		t.Fatalf("nil 录制器关闭应返回 nil: %v", err)
	}
	if strings.Compare(nilRec.Path(), ``) != 0 || nilRec.Size() != 0 {
		t.Fatal("nil 录制器应返回零值")
	}
}

func TestSessionRecorderConcurrentWrite(t *testing.T) {
	buf := &bytes.Buffer{}
	rec, err := NewSessionRecorder(&recorderParams{Writer: nopWriteCloser{buf}, Path: "p", Cols: 80, Rows: 24})
	if err != nil {
		t.Fatalf("创建录制器失败: %v", err)
	}
	done := make(chan struct{})
	for i := 0; i < 8; i++ {
		go func() {
			defer func() { done <- struct{}{} }()
			for j := 0; j < 20; j++ {
				rec.WriteOutput([]byte("x"))
			}
		}()
	}
	for i := 0; i < 8; i++ {
		<-done
	}
	_ = rec.Close()
	// 8 并发 × 20 次 + 1 行头
	if lines := castLines(t, buf.String()); len(lines) != 161 {
		t.Fatalf("并发写入事件数不正确: %d", len(lines))
	}
}

// decodeEvent 解析一行事件为通用数组。
func decodeEvent(t *testing.T, line string) []interface{} {
	t.Helper()
	var ev []interface{}
	if err := json.Unmarshal([]byte(line), &ev); err != nil {
		t.Fatalf("事件行应可解析: %q %v", line, err)
	}
	if len(ev) != 3 {
		t.Fatalf("事件行应为 3 元素数组: %q", line)
	}
	return ev
}
