// record.go 会话录制器（asciinema v2 cast 格式）。
//
// 格式约定（与 asciinema 官方一致，前端播放器可直接播放）：
//
//	第 1 行：{"version":2,"width":80,"height":24,"timestamp":...,"title":"...","env":{...}}
//	后续行：  [相对秒, "o", "输出内容"]      输出事件
//	          [相对秒, "r", "80x24"]       窗口尺寸变化事件
//
// 纯追加写、无外部依赖；写入器与路径由 ReplayStore 提供，
// 录制生命周期严格绑定会话生命周期（会话收尾时 Close）。
package bastion

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"
)

// castHeader asciinema v2 文件头
type castHeader struct {
	Version   int               `json:"version"`         // 格式版本号（固定为 2）
	Width     int               `json:"width"`           // 终端列数
	Height    int               `json:"height"`          // 终端行数
	Timestamp int64             `json:"timestamp"`       // 开始时间戳（秒）
	Title     string            `json:"title,omitempty"` // 录制标题
	Env       map[string]string `json:"env,omitempty"`   // 终端环境变量（SHELL / TERM）
}

// SessionRecorder asciinema v2 录制器（并发安全，可被输出泵与旁观者同时调用）。
type SessionRecorder struct {
	mu     sync.Mutex    // 并发锁，保护缓冲写入与计数
	w      *bufio.Writer // 缓冲写入器
	closer io.Closer     // 底层写入器（Close 时统一关闭）
	path   string        // 录制文件相对路径（用于回传记录）
	start  time.Time     // 录制起始时刻（事件时间以此为零点）
	size   int64         // 已写入字节数
	closed bool          // 是否已关闭（关闭后不再写入）
}

// recorderParams 创建录制器所需的入参。
//
// 聚成结构体而非散参数：gvt 门禁限制单函数最多 4 个参数，而录制器的
// 「写入器 + 路径 + 尺寸 + 标题」四项缺一不可，其中 cols/rows/title 都是
// 描述同一份文件头的元信息，拆开反而更容易在调用点接错顺序。
type recorderParams struct {
	Writer io.WriteCloser // 底层写入器（由 ReplayStore 提供）
	Path   string         // 录制文件相对路径（仅用于回传记录）
	Cols   int            // 终端列数
	Rows   int            // 终端行数
	Title  string         // 录制标题（通常为登录账号）
}

// NewSessionRecorder 创建录制器并写入文件头。
func NewSessionRecorder(p *recorderParams) (*SessionRecorder, error) {
	if p == nil || p.Writer == nil {
		return nil, fmt.Errorf(`录制写入器为空`)
	}
	cols, rows := p.Cols, p.Rows
	if cols <= 0 || rows <= 0 {
		cols, rows = 80, 24
	}
	r := &SessionRecorder{
		w:      bufio.NewWriterSize(p.Writer, 16*1024),
		closer: p.Writer,
		path:   p.Path,
		start:  time.Now(),
	}
	header := castHeader{
		Version:   2,
		Width:     cols,
		Height:    rows,
		Timestamp: r.start.Unix(),
		Title:     p.Title,
		Env: map[string]string{
			`SHELL`: `/bin/bash`,
			`TERM`:  terminalType,
		},
	}
	line, err := json.Marshal(header)
	if err != nil {
		_ = p.Writer.Close()
		return nil, err
	}
	if _, err := r.writeLine(append(line, '\n')); err != nil {
		_ = p.Writer.Close()
		return nil, err
	}
	return r, nil
}

// Path 录制文件相对路径
func (r *SessionRecorder) Path() string {
	if r == nil {
		return ``
	}
	return r.path
}

// Size 已写入字节数（含缓冲区中尚未刷盘的部分）
func (r *SessionRecorder) Size() int64 {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.size
}

// WriteOutput 记录一段终端输出
func (r *SessionRecorder) WriteOutput(b []byte) {
	if r == nil || len(b) == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	r.writeEvent(`o`, string(b))
}

// WriteResize 记录一次窗口尺寸变化
func (r *SessionRecorder) WriteResize(cols, rows int) {
	if r == nil || cols <= 0 || rows <= 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	r.writeEvent(`r`, fmt.Sprintf(`%dx%d`, cols, rows))
}

// Close 刷盘并关闭底层写入器（幂等）。
func (r *SessionRecorder) Close() error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	r.closed = true
	flushErr := r.w.Flush()
	closeErr := r.closer.Close()
	if flushErr != nil {
		return flushErr
	}
	return closeErr
}

// writeEvent 写入一条事件行；调用方须已持锁
func (r *SessionRecorder) writeEvent(kind, data string) {
	ts := float64(time.Since(r.start).Microseconds()) / 1e6
	line, err := json.Marshal([]interface{}{ts, kind, data})
	if err != nil {
		return
	}
	_, _ = r.writeLine(append(line, '\n'))
}

// writeLine 写入并计数；调用方须已持锁
func (r *SessionRecorder) writeLine(b []byte) (int, error) {
	n, err := r.w.Write(b)
	r.size += int64(n)
	return n, err
}
