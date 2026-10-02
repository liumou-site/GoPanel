package logger

// sshguard.go：SSH 守护（ssh-guardian）域专用日志（双写）。
//
//   - 专用文件 /var/log/gopanel/ssh-guardian.log：守护域全部日志（监控循环
//     生命周期、周期检查、库内备份/恢复明细与失败原因），按追加语义保留
//     历史，便于追溯多次检查 / 恢复的时间线；包内自带 host 注入的库日志
//     （SetLogHandler）与本模块事件共用该文件；
//   - 主日志（console + gopanel.log）：同步双写相同内容，保证只检索主日志
//     也能看到守护事件。
//
// 写入器按路径登记复用（见 file_target.go），与 db-init.log / upgrade.log 同一
// 约束：同一路径只保留一个常驻句柄，随 Reload 重开、Close 释放。
// 文件不可用（如目录只读）时自动降级（仅主日志），绝不阻断守护流程。

import (
	"path/filepath"
	"sync"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

const sshGuardianLogFile = `ssh-guardian.log`

var (
	sshGuardianMu     sync.Mutex
	sshGuardianLogger *zap.Logger
)

// sshGuardianLogPath SSH 守护日志文件路径（与主日志同目录）
func sshGuardianLogPath() string {
	return filepath.Join(logDir(), sshGuardianLogFile)
}

// SSHGuardianLogger 返回 SSH 守护专用 logger（仅写文件，追加语义保留守护历史，
// 含 Debug 级明细）。目录不可用等场景返回 nil（调用方降级为主日志双写）。
func SSHGuardianLogger() *zap.Logger {
	sshGuardianMu.Lock()
	defer sshGuardianMu.Unlock()
	if sshGuardianLogger != nil {
		return sshGuardianLogger
	}
	target := openFileWriterTarget(sshGuardianLogPath())
	if target == nil {
		return nil
	}
	sshGuardianLogger = zap.New(
		zapcore.NewCore(
			zapcore.NewJSONEncoder(encoderConfig),
			target.WriteSyncer(),
			zap.NewAtomicLevelAt(zapcore.DebugLevel),
		),
		zap.AddCaller(),
		zap.AddCallerSkip(1),
		zap.AddStacktrace(zapcore.ErrorLevel),
	)
	return sshGuardianLogger
}

// ResetSSHGuardian 重置 SSH 守护日志（目录 / 文件上限变化后由 Reload 调用重开目标）。
// 追加语义：不截断旧内容，守护历史跨启动保留。
func ResetSSHGuardian() {
	sshGuardianMu.Lock()
	p := sshGuardianLogPath()
	sshGuardianLogger = nil
	sshGuardianMu.Unlock()
	closeFileWriterTarget(p)
}

// sshGuardianDual 主日志与 SSH 守护专用文件双写。
func sshGuardianDual(level zapcore.Level, msg string, fields ...zap.Field) {
	switch level {
	case zapcore.WarnLevel:
		Warn(msg, fields...)
	case zapcore.ErrorLevel:
		Error(msg, fields...)
	default:
		Info(msg, fields...)
	}
	if l := SSHGuardianLogger(); l != nil {
		switch level {
		case zapcore.WarnLevel:
			l.Warn(msg, fields...)
		case zapcore.ErrorLevel:
			l.Error(msg, fields...)
		default:
			l.Info(msg, fields...)
		}
	}
}

// SSHGuardianDebug 记录 SSH 守护域调试日志：主日志 + 专用 ssh-guardian.log。
func SSHGuardianDebug(msg string, fields ...zap.Field) {
	sshGuardianDual(zapcore.DebugLevel, msg, fields...)
}

// SSHGuardianInfo 记录 SSH 守护域信息日志：主日志 + 专用 ssh-guardian.log。
func SSHGuardianInfo(msg string, fields ...zap.Field) {
	sshGuardianDual(zapcore.InfoLevel, msg, fields...)
}

// SSHGuardianWarn 记录 SSH 守护域警告日志：主日志 + 专用 ssh-guardian.log。
func SSHGuardianWarn(msg string, fields ...zap.Field) {
	sshGuardianDual(zapcore.WarnLevel, msg, fields...)
}

// SSHGuardianError 记录 SSH 守护域错误日志：主日志 + 专用 ssh-guardian.log。
func SSHGuardianError(msg string, fields ...zap.Field) {
	sshGuardianDual(zapcore.ErrorLevel, msg, fields...)
}

// SyncSSHGuardian 落盘 SSH 守护日志（进程退出前调用）
func SyncSSHGuardian() {
	if sshGuardianLogger != nil {
		_ = sshGuardianLogger.Sync()
	}
}
