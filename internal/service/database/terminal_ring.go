// terminal_ring.go 终端输出的有界环形缓冲（重连回放用）。
//
// 只保留最近 limit 字节，写入 O(chunk)；超限就裁掉最旧部分并复制，
// 避免 append 后的底层数组长期持有远超上限的内存。
package database

import "sync"

// terminalRingLimit 单会话回放上限（64 个会话最坏约 16MB）。
const terminalRingLimit = 256 * 1024

// terminalRing 有界字节缓冲，并发安全。
type terminalRing struct {
	mu    sync.Mutex
	buf   []byte
	limit int
}

// newTerminalRing 创建环形缓冲（limit<=0 时取默认值）。
func newTerminalRing(limit int) *terminalRing {
	if limit <= 0 {
		limit = terminalRingLimit
	}
	return &terminalRing{limit: limit, buf: make([]byte, 0, limit)}
}

// Write 追加输出，超出上限仅保留尾部 limit 字节。
func (r *terminalRing) Write(p []byte) {
	if len(p) == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(p) >= r.limit {
		r.buf = append([]byte(nil), p[len(p)-r.limit:]...)
		return
	}
	r.buf = append(r.buf, p...)
	if extra := len(r.buf) - r.limit; extra > 0 {
		r.buf = append([]byte(nil), r.buf[extra:]...)
	}
}

// Bytes 返回当前缓冲的拷贝。
func (r *terminalRing) Bytes() []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]byte(nil), r.buf...)
}

// Len 当前字节数。
func (r *terminalRing) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.buf)
}
