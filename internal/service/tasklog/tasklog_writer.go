// tasklog_writer.go 任务日志的常驻写入器：一个任务一条文件句柄，追加写。
//
// 为什么不每次 Write 都 open/close：镜像拉取的逐层进度事件是**高频**的
// （大镜像一次拉取上万个事件），每个事件都 open + write + close 会把
// syscall 开销堆成可观的比例。任务的生命周期天然适配「打开一次、写完关闭」——
// Runner 创建时打开，任务结束时关闭。
//
// 两个必须守住的边界：
//   - 写入串行化：进度事件来自拉取的 for-select 单 goroutine，但 Logf 也可能
//     被步骤里的其它 goroutine 调用，句柄层加锁兜底；
//   - 失败降级：目录不可写时返回 nil Writer，调用方按「日志只在内存尾部窗口」
//     继续跑，绝不因为日志写不出来而中断任务。
package tasklog

import (
	"os"
	"strings"
	"sync"
)

// Writer 单个任务的日志文件写入器（追加语义）。
type Writer struct {
	mu     sync.Mutex
	file   *os.File
	closed bool
	// broken 写入已失败（只告警一次，避免刷屏）；置位后所有写入静默丢弃
	broken bool
}

// OpenWriter 打开任务日志写入器（创建目录与文件）。
// 目录 / 文件不可用时返回 (nil, err)，调用方应降级而不是中断任务。
func OpenWriter(id, typ string) (*Writer, error) {
	if err := os.MkdirAll(dir(), 0o750); err != nil {
		return nil, err
	}
	// #nosec G304 -- 路径由 FileName 白名单过滤后拼接（见 FileName 注释）
	f, err := os.OpenFile(Path(id, typ), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	return &Writer{file: f}, nil
}

// Write 追加一条日志。返回是否真正写入（false 表示句柄已失效，调用方无需重试）。
func (w *Writer) Write(content string) bool {
	if w == nil || strings.Compare(content, ``) == 0 {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.broken || w.file == nil {
		return false
	}
	if _, err := w.file.WriteString(content); err != nil {
		w.broken = true
		return false
	}
	// 不以换行结尾时补一个，避免下一条日志被拼到同一行
	if content[len(content)-1] != '\n' {
		if _, err := w.file.WriteString("\n"); err != nil {
			w.broken = true
		}
	}
	return true
}

// Broken 写入是否已失败（调用方据此决定要不要告警）
func (w *Writer) Broken() bool {
	if w == nil {
		return true
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.broken
}

// Close 关闭句柄（幂等）
func (w *Writer) Close() {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	w.closed = true
	if w.file != nil {
		_ = w.file.Close()
		w.file = nil
	}
}
