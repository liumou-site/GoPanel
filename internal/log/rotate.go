package logger

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"go.uber.org/zap/zapcore"
)

const defaultRotateMaxSize = defaultFileMaxSizeMB << 20 // 未显式指定上限时的兜底（与配置默认值一致，20MB）

// RotatingFileWriter 按大小轮转的日志文件写入器：
// 超过 maxSize 时将当前文件重命名为「原名.时间戳.log」后重新打开新文件。
type RotatingFileWriter struct {
	// mu 串行化 Write/Close/Sync，防止并发写互相覆盖
	mu sync.Mutex
	// path 当前日志文件路径
	path string
	// maxSize 单文件最大字节数，超过即轮转
	maxSize int64
	// file 当前打开的文件句柄（Close 后置 nil）
	file *os.File
	// curSize 当前文件已写入字节数
	curSize int64
}

// NewRotatingFileWriter 创建轮转写入器，目录不存在时自动创建
func NewRotatingFileWriter(path string, maxSize int64) (*RotatingFileWriter, error) {
	if maxSize <= 0 {
		maxSize = defaultRotateMaxSize
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	w := &RotatingFileWriter{path: path, maxSize: maxSize}
	if err := w.open(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *RotatingFileWriter) open() error {
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return err
	}
	w.file = f
	w.curSize = info.Size()
	return nil
}

// Write 写入日志并在超过 maxSize 时触发轮转。
// 原则：只轮转、不停写——轮转失败时重开当前文件继续追加，绝不返回错误丢日志行。
func (w *RotatingFileWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		if err := w.open(); err != nil {
			return 0, err
		}
	}
	if w.curSize+int64(len(p)) > w.maxSize {
		// rotate 内部保证：无论重命名成功与否，返回时 w.file 都可继续写入
		_ = w.rotate()
	}
	n, err := w.file.Write(p)
	if err != nil {
		return 0, err
	}
	w.curSize += int64(n)
	return n, nil
}

func (w *RotatingFileWriter) rotate() error {
	if w.file != nil {
		_ = w.file.Close()
		w.file = nil
	}
	if err := os.Rename(w.path, w.backupPath()); err != nil {
		// 轮转失败（备份名被占用 / 权限等）不能停止写日志：
		// 重开当前文件继续追加，等下一次写入再尝试轮转
		return w.open()
	}
	return w.open()
}

// backupPath 生成轮转备份文件名：原名.时间戳.log；
// 同一秒内发生多次轮转时追加序号后缀，避免备份互相覆盖。
func (w *RotatingFileWriter) backupPath() string {
	ts := time.Now().Format("20060102-150405")
	backup := w.path + "." + ts + ".log"
	if _, err := os.Stat(backup); err != nil {
		return backup
	}
	for i := 1; ; i++ {
		candidate := fmt.Sprintf("%s.%s-%d.log", w.path, ts, i)
		if _, err := os.Stat(candidate); err != nil {
			return candidate
		}
	}
}

// Close 关闭底层文件
func (w *RotatingFileWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file != nil {
		err := w.file.Close()
		w.file = nil
		return err
	}
	return nil
}

// Sync 落盘
func (w *RotatingFileWriter) Sync() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file != nil {
		return w.file.Sync()
	}
	return nil
}

// Path 当前写入的日志文件路径
func (w *RotatingFileWriter) Path() string {
	return w.path
}

// WriteSyncer 适配为 zapcore.WriteSyncer
func (w *RotatingFileWriter) WriteSyncer() zapcore.WriteSyncer {
	return &rotatingWriteSyncer{w: w}
}

type rotatingWriteSyncer struct {
	// w 被适配的轮转写入器
	w *RotatingFileWriter
}

func (s *rotatingWriteSyncer) Write(p []byte) (int, error) {
	return s.w.Write(p)
}

func (s *rotatingWriteSyncer) Sync() error {
	return s.w.Sync()
}
