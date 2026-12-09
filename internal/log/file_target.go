// file_target.go 文件日志目标（按路径复用 + 加锁串行化）。
//
// 两个必须守住的约束：
//  1. 同一路径只能有一个「常驻」写入器。若各自打开句柄，
//     重启场景下 O_TRUNC 后的内容会写进失效 fd，
//     db-init.log 里就看不到启动自检与首个失败原因（Issue #113）。
//  2. 普通文件（os.File / 轮转写入器）并发 Write 会互相覆盖，
//     同一进程内主日志、db-init 明细、终端三路可能同时落盘，必须串行化。
package logger

import (
	"sync"

	"go.uber.org/zap/zapcore"
)

// fileWriterTarget 已打开的文件日志目标：供 dbinit.go 复用同一写入器。
// 复用而非重复打开是关键——同一路径在「上一次初始化」留下的句柄上继续写，
// 会让本次启动的内容写进已被 O_TRUNC 失效的 fd（表现为 db-init.log 里
// 看不到启动自检与失败原因）。路径变化（如测试切换 GOPANEL_LOG_DIR）时
// 自动弃用旧句柄并重新打开。
type fileWriterTarget struct {
	// mu 保护 writer 的串行化锁（复用同一目标时加锁）
	mu *sync.Mutex
	// writer 按路径常驻的轮转写入器
	writer *RotatingFileWriter
	// logPath 该目标对应的日志文件路径
	logPath string
}

// openFileWriterTarget 返回指定路径的文件日志目标（常驻句柄复用，否则新建）。
// 目录或文件不可用时返回 nil，调用方应降级为「仅终端输出」。
func openFileWriterTarget(path string) *fileWriterTarget {
	fileTargetsMu.Lock()
	if t, ok := fileTargets[path]; ok {
		fileTargetsMu.Unlock()
		return t
	}
	w, err := NewRotatingFileWriter(path, fileMaxSize)
	if err != nil {
		noteLogChainIssue(`打开日志文件 ` + path + ` 失败（` + err.Error() + `），仅保留控制台输出`)
		fileTargetsMu.Unlock()
		// 日志器已就绪时立刻补记；启动早期则先排队，由 activateLogger 统一写出
		flushLogChainIssues(Logger)
		return nil
	}
	t := &fileWriterTarget{mu: &sync.Mutex{}, writer: w, logPath: path}
	fileTargets[path] = t
	fileTargetsMu.Unlock()
	flushLogChainIssues(Logger)
	return t
}

// WriteSyncer 返回加锁的写入目标
func (t *fileWriterTarget) WriteSyncer() zapcore.WriteSyncer {
	return lockedWriter(t.writer.WriteSyncer())
}

// closeFileWriterTarget 关闭并移除指定路径的文件日志目标（重新打开前调用）
func closeFileWriterTarget(path string) {
	fileTargetsMu.Lock()
	defer fileTargetsMu.Unlock()
	if t, ok := fileTargets[path]; ok {
		_ = t.writer.Close()
		delete(fileTargets, path)
	}
}

// closeAllFileTargets 关闭并清理全部文件日志目标（主日志 Close 与测试使用）
func closeAllFileTargets() {
	fileTargetsMu.Lock()
	defer fileTargetsMu.Unlock()
	for path, t := range fileTargets {
		_ = t.writer.Close()
		delete(fileTargets, path)
	}
}

// lockedWriter 用互斥锁包装 WriteSyncer（重复包装无副作用）
func lockedWriter(ws zapcore.WriteSyncer) zapcore.WriteSyncer {
	if _, ok := ws.(*lockedWriteSyncer); ok {
		return ws
	}
	return &lockedWriteSyncer{ws: ws}
}

// lockedWriteSyncer 串行化底层写入器：普通文件（os.File）并发 Write 会互相覆盖，
// 同一进程内多个 logger（主日志 / db-init 明细 / 终端）可能同时写入。
type lockedWriteSyncer struct {
	// mu 串行化底层写入，防止并发 Write 互相覆盖
	mu sync.Mutex
	// ws 被包装的实际写入器
	ws zapcore.WriteSyncer
}

func (s *lockedWriteSyncer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ws.Write(p)
}

func (s *lockedWriteSyncer) Sync() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ws.Sync()
}
