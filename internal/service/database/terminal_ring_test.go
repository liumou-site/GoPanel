package database

import (
	"strings"
	"testing"
)

func TestTerminalRingWriteAndBytes(t *testing.T) {
	r := newTerminalRing(0)
	if r.Len() != 0 {
		t.Fatalf("新缓冲应为空，实际 %d", r.Len())
	}
	r.Write([]byte("hello "))
	r.Write([]byte("world"))
	if got := string(r.Bytes()); strings.Compare(got, "hello world") != 0 {
		t.Fatalf("缓冲内容不符，实际 %q", got)
	}
	// Bytes 必须是拷贝，外部修改不污染内部
	b := r.Bytes()
	b[0] = 'X'
	if strings.Compare(string(r.Bytes()), "hello world") != 0 {
		t.Fatal("Bytes 应返回独立拷贝")
	}
}

func TestTerminalRingKeepsTail(t *testing.T) {
	r := newTerminalRing(8)
	r.Write([]byte("abcdefgh")) // 正好填满
	r.Write([]byte("ijk"))      // 回绕
	if got := string(r.Bytes()); strings.Compare(got, "defghijk") != 0 {
		t.Fatalf("超限应只保留尾部 8 字节，实际 %q", got)
	}
	// 单次写入超过上限
	r.Write([]byte(strings.Repeat("x", 20)))
	out := string(r.Bytes())
	if len(out) != 8 || strings.Compare(out, strings.Repeat("x", 8)) != 0 {
		t.Fatalf("超大写入应截成 8 字节，实际 %q", out)
	}
	r.Write(nil)
	if len(r.Bytes()) != 8 {
		t.Fatal("空写入不应改变内容")
	}
}

func TestTerminalRingConcurrent(t *testing.T) {
	r := newTerminalRing(1024)
	done := make(chan struct{})
	for i := 0; i < 8; i++ {
		go func() {
			for j := 0; j < 100; j++ {
				r.Write([]byte("x"))
				_ = r.Bytes()
			}
			done <- struct{}{}
		}()
	}
	for i := 0; i < 8; i++ {
		<-done
	}
	if r.Len() != 800 {
		t.Fatalf("并发写入长度应 800，实际 %d", r.Len())
	}
}
