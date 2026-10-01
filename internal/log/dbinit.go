package logger

// dbinit.go：数据库初始化专用日志（三层输出）。
//
//   - 专用文件 data/logs/db-init.log：完整过程信息（服务启动自检 + 连接/迁移明细）
//   - 主日志（console + gopanel.log）：仅开始/结束两条汇总（DBInitStart / DBInitEnd）
//   - 终端 stdout：保留完整日志（明细与错误均可见）
//
// 写入器按路径登记复用（见 file_target.go 的 openFileWriterTarget）：
// 同一路径只允许存在一个常驻句柄，否则「上一次初始化留下的句柄」
// 会让本次 O_TRUNC 后的内容写进已失效的 fd（表现为 db-init.log 里看不到启动自检）。
// 每次启动覆盖旧文件（截断而非追加），保证首个失败原因始终在最前面。
//
// 文件不可用时自动降级（明细仅终端），绝不阻断启动。

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

const dbInitLogFile = `db-init.log`

var (
	dbInitMu     sync.Mutex
	dbInitLogger *zap.Logger
	consoleOnce  sync.Once
	consoleLog   *zap.Logger
)

// dbInitLogPath 数据库初始化日志文件路径（与主日志同目录）
func dbInitLogPath() string {
	return filepath.Join(logDir(), dbInitLogFile)
}

// consoleLogger 终端完整输出（仅 stdout，与主日志文件解耦）。
// 级别与主日志共享（SetLevel 后同步生效）。
func consoleLogger() *zap.Logger {
	consoleOnce.Do(func() {
		consoleLog = zap.New(
			zapcore.NewCore(
				zapcore.NewJSONEncoder(encoderConfig),
				zapcore.AddSync(os.Stdout),
				level,
			),
			zap.AddCaller(),
			zap.AddCallerSkip(2), // 调用方 → DBInit* → consoleLog.Info
			zap.AddStacktrace(zapcore.ErrorLevel),
		)
	})
	return consoleLog
}

// DBInitLogger 返回数据库初始化专用 logger（仅写文件，每次启动覆盖旧内容）。
// 目录不可写等场景返回 nil。
//
// 复用按路径登记的文件写入器（见 openFileWriterTarget）——
// 若这里自行打开句柄，重启场景下 O_TRUNC 后的内容会写进上一个句柄对应的
// 失效 fd，db-init.log 里就只剩「最后一次成功打开」的内容，
// 启动自检与首个失败原因全部丢失（Issue #113 的排障断点）。
//
// 每次进程内「重新初始化」（测试或重复调用 Init）会清空并重开该文件，
// 保证覆盖语义与「一次进程 = 一份 db-init.log」一致。
func DBInitLogger() *zap.Logger {
	dbInitMu.Lock()
	defer dbInitMu.Unlock()
	if dbInitLogger != nil {
		return dbInitLogger
	}
	p := dbInitLogPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, `logger: 创建日志目录 `+filepath.Dir(p)+` 失败（`+err.Error()+`），数据库初始化日志仅终端输出`)
		return nil
	}
	// 覆盖语义：清空旧内容并丢弃可能残留的句柄，重新打开后再挂 logger
	closeFileWriterTarget(p)
	if err := os.Truncate(p, 0); err != nil && !os.IsNotExist(err) {
		fmt.Fprintln(os.Stderr, `logger: 清空数据库初始化日志 `+p+` 失败（`+err.Error()+`），将在原文件后追加`)
	}
	target := openFileWriterTarget(p)
	if target == nil {
		return nil
	}
	dbInitLogger = zap.New(
		zapcore.NewCore(
			zapcore.NewJSONEncoder(encoderConfig),
			target.WriteSyncer(),
			zap.NewAtomicLevelAt(zapcore.DebugLevel),
		),
		zap.AddCaller(),
		zap.AddCallerSkip(1),
		zap.AddStacktrace(zapcore.ErrorLevel),
	)
	return dbInitLogger
}

// ResetDBInit 重置数据库初始化日志状态（下次 DBInit* 时重新打开并清空文件）。
// 由日志总入口 Init 在「同一进程重新初始化」时调用，保持与主日志一致的重开语义。
func ResetDBInit() {
	dbInitMu.Lock()
	p := dbInitLogPath()
	dbInitLogger = nil
	dbInitMu.Unlock()
	closeFileWriterTarget(p)
}

// DBInit 记录数据库初始化明细：终端 + 专用文件（不写主日志文件）。
func DBInit(msg string, fields ...zap.Field) {
	consoleLogger().Info(msg, fields...)
	if l := DBInitLogger(); l != nil {
		l.Info(msg, fields...)
	}
}

// DBInitError 记录数据库初始化错误：终端 + 专用文件（不写主日志文件）。
func DBInitError(msg string, fields ...zap.Field) {
	consoleLogger().Error(msg, fields...)
	if l := DBInitLogger(); l != nil {
		l.Error(msg, fields...)
	}
}

// DBInitStart 记录数据库初始化开始：主日志（console+file）+ 专用文件。
func DBInitStart(msg string, fields ...zap.Field) {
	Info(msg, fields...)
	if l := DBInitLogger(); l != nil {
		l.Info(msg, fields...)
	}
}

// DBInitEnd 记录数据库初始化结束：主日志（console+file）+ 专用文件。
func DBInitEnd(msg string, fields ...zap.Field) {
	Info(msg, fields...)
	if l := DBInitLogger(); l != nil {
		l.Info(msg, fields...)
	}
}

// SyncDBInit 落盘数据库初始化日志（进程退出前调用）
func SyncDBInit() {
	if dbInitLogger != nil {
		_ = dbInitLogger.Sync()
	}
}

// CloseDBInit 落盘数据库初始化日志（进程退出前调用）。
// 写入器与主日志共用（见 openFileWriterTarget），此处不关闭文件句柄，
// 实际关闭由主日志的 Close 负责，避免关掉主日志仍在使用的文件。
func CloseDBInit() {
	SyncDBInit()
}
