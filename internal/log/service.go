package logger

// service.go 系统服务管理专用日志（单写 service.log）。
//
// 服务安装 / 卸载 / 启停（-install / -uninstall / -service）刻意排在
// 主日志初始化之前执行（见 internal/app/main.go）：这些命令必须在
// 「配置损坏 / 数据库连不上 / 日志目录不可写」时仍能给出结果，
// 绝不能被启动链路的前置条件绑死。
//
// 代价是主 logger 在这条路径上尚未 Init（logger.Logger 为 nil），
// 结构化日志会全部丢失——卸载失败时只剩终端上滚过去的几行 stdout。
// 本文件补上这块缺口：服务管理动作的每一步（开始 / 结果 / 失败原因）
// 独立落盘到 service.log，追加语义保留历史，便于事后追溯
// 「什么时候装的、卸载是否真的停掉了进程」。
//
// 只写专用文件、不双写主日志：主日志此刻本就不存在，双写无从谈起。
// 文件不可用时静默降级（openFileWriterTarget 已回落 stderr 提示），
// 绝不阻断卸载流程本身。

import (
	"path/filepath"
	"sync"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

const serviceLogFile = `service.log`

var (
	serviceMu     sync.Mutex
	serviceLogger *zap.Logger
)

// serviceLogPath 服务管理日志文件路径（与主日志同目录）
func serviceLogPath() string {
	return filepath.Join(logDir(), serviceLogFile)
}

// ServiceLogger 返回服务管理专用 logger（仅写文件，追加语义保留操作历史）。
// 目录不可写等场景返回 nil，调用方直接放弃落盘（终端输出仍是唯一出口，
// 不因日志不可用而中断卸载）。
//
// 复用按路径登记的文件写入器（见 openFileWriterTarget），
// 与 db-init.log / upgrade.log / install.log 同一约束。
func ServiceLogger() *zap.Logger {
	serviceMu.Lock()
	defer serviceMu.Unlock()
	if serviceLogger != nil {
		return serviceLogger
	}
	target := openFileWriterTarget(serviceLogPath())
	if target == nil {
		return nil
	}
	serviceLogger = zap.New(
		zapcore.NewCore(
			zapcore.NewJSONEncoder(encoderConfig),
			target.WriteSyncer(),
			zap.NewAtomicLevelAt(zapcore.DebugLevel),
		),
		zap.AddCaller(),
		zap.AddCallerSkip(1),
		zap.AddStacktrace(zapcore.ErrorLevel),
	)
	return serviceLogger
}

// serviceRecord 写一条服务管理日志（level 为 info / warn / error）。
func serviceRecord(level zapcore.Level, msg string, fields ...zap.Field) {
	l := ServiceLogger()
	if l == nil {
		return
	}
	switch level {
	case zapcore.WarnLevel:
		l.Warn(msg, fields...)
	case zapcore.ErrorLevel:
		l.Error(msg, fields...)
	default:
		l.Info(msg, fields...)
	}
}

// ServiceInfo 记录服务管理信息日志（动作开始 / 步骤完成 / 结论）
func ServiceInfo(msg string, fields ...zap.Field) {
	serviceRecord(zapcore.InfoLevel, msg, fields...)
}

// ServiceWarn 记录服务管理警告日志（如软链被占用、残留项未清理）
func ServiceWarn(msg string, fields ...zap.Field) {
	serviceRecord(zapcore.WarnLevel, msg, fields...)
}

// ServiceError 记录服务管理错误日志（环境校验失败、systemd 调用失败等）
func ServiceError(msg string, fields ...zap.Field) {
	serviceRecord(zapcore.ErrorLevel, msg, fields...)
}

// ResetService 重置服务管理日志（追加语义：不截断旧内容）。
// 由 Reload 在日志目录 / 文件上限变化后调用，保证下次写入指向新路径。
func ResetService() {
	serviceMu.Lock()
	p := serviceLogPath()
	serviceLogger = nil
	serviceMu.Unlock()
	closeFileWriterTarget(p)
}

// SyncService 落盘服务管理日志（进程退出前调用）
func SyncService() {
	if serviceLogger != nil {
		_ = serviceLogger.Sync()
	}
}
