package logger

import (
	"go.uber.org/zap"
)

// 结构化日志入口。统一使用 zap.Field 传递上下文字段，
// 不提供 printf / fmt 格式化变体——禁止用格式化字符串拼日志，
// 以保证日志可被机器检索与聚合（message 为固定短语，上下文进字段）。

// Debug 记录 debug 级别结构化日志
func Debug(msg string, fields ...zap.Field) {
	if Logger != nil {
		Logger.Debug(msg, fields...)
	}
}

// Info 记录 info 级别结构化日志
func Info(msg string, fields ...zap.Field) {
	if Logger != nil {
		Logger.Info(msg, fields...)
	}
}

// Warn 记录 warn 级别结构化日志
func Warn(msg string, fields ...zap.Field) {
	if Logger != nil {
		Logger.Warn(msg, fields...)
	}
}

// Error 记录 error 级别结构化日志（自动附带堆栈）
func Error(msg string, fields ...zap.Field) {
	if Logger != nil {
		Logger.Error(msg, fields...)
	}
}

// Fatal 记录 fatal 级别结构化日志后退出进程
func Fatal(msg string, fields ...zap.Field) {
	if Logger != nil {
		Logger.Fatal(msg, fields...)
	}
}

// With 派生带附加字段的 Logger 实例（用于 request_id 注入等场景）
func With(fields ...zap.Field) *zap.Logger {
	if Logger == nil {
		return nil
	}
	return Logger.With(fields...)
}

// Sync 刷新缓冲，进程退出前调用
func Sync() {
	if Logger != nil {
		_ = Logger.Sync()
	}
	if rotatingFile != nil {
		_ = rotatingFile.Sync()
	}
	SyncSSHGuardian()
}

// Close 关闭日志文件输出并释放句柄（进程退出前调用，
// 先 Sync 后 Close；关闭后仅保留控制台输出）
func Close() {
	if rotatingFile != nil {
		_ = rotatingFile.Close()
		rotatingFile = nil
	}
	// 专用日志（db-init.log）等文件目标一并关闭，避免进程退出后句柄残留
	closeAllFileTargets()
}
