package logger

// upgrade.go：升级检测 / 升级链路专用日志（双写）。
//
//   - 专用文件 /var/log/gopanel/upgrade.log：升级域全部日志（检测、下载、
//     替换、重启生效、回滚），按追加语义保留历史（不随启动截断），
//     便于追溯多次升级的时间线
//   - 主日志（console + gopanel.log）：同步双写相同内容（双写，见 UpgradeInfo 等），
//     保证只检索主日志也能看到升级事件
//
// 写入器按路径登记复用（见 file_target.go），与 db-init.log / 主日志同一约束。
// 文件不可用时自动降级（仅主日志），绝不阻断升级流程。

import (
	"path/filepath"
	"sync"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

const upgradeLogFile = `upgrade.log`

var (
	upgradeMu     sync.Mutex
	upgradeLogger *zap.Logger
)

// upgradeLogPath 升级日志文件路径（与主日志同目录）
func upgradeLogPath() string {
	return filepath.Join(logDir(), upgradeLogFile)
}

// UpgradeLogger 返回升级专用 logger（仅写文件，追加语义保留升级历史）。
// 目录不可用等场景返回 nil（调用方降级为主日志双写）。
func UpgradeLogger() *zap.Logger {
	upgradeMu.Lock()
	defer upgradeMu.Unlock()
	if upgradeLogger != nil {
		return upgradeLogger
	}
	p := upgradeLogPath()
	target := openFileWriterTarget(p)
	if target == nil {
		return nil
	}
	upgradeLogger = zap.New(
		zapcore.NewCore(
			zapcore.NewJSONEncoder(encoderConfig),
			target.WriteSyncer(),
			zap.NewAtomicLevelAt(zapcore.DebugLevel),
		),
		zap.AddCaller(),
		zap.AddCallerSkip(1),
		zap.AddStacktrace(zapcore.ErrorLevel),
	)
	return upgradeLogger
}

// ResetUpgrade 重置升级日志（目录 / 文件上限变化后由 Reload 调用重开目标）。
// 追加语义：不截断旧内容，升级历史跨启动保留。
func ResetUpgrade() {
	upgradeMu.Lock()
	p := upgradeLogPath()
	upgradeLogger = nil
	upgradeMu.Unlock()
	closeFileWriterTarget(p)
}

// upgradeDual 主日志与升级专用文件双写。
func upgradeDual(level zapcore.Level, msg string, fields ...zap.Field) {
	switch level {
	case zapcore.WarnLevel:
		Warn(msg, fields...)
	case zapcore.ErrorLevel:
		Error(msg, fields...)
	default:
		Info(msg, fields...)
	}
	if l := UpgradeLogger(); l != nil {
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

// UpgradeInfo 记录升级域信息日志：主日志（console+file）+ 专用 upgrade.log。
func UpgradeInfo(msg string, fields ...zap.Field) {
	upgradeDual(zapcore.InfoLevel, msg, fields...)
}

// UpgradeWarn 记录升级域警告日志：主日志 + 专用 upgrade.log。
func UpgradeWarn(msg string, fields ...zap.Field) {
	upgradeDual(zapcore.WarnLevel, msg, fields...)
}

// UpgradeError 记录升级域错误日志：主日志 + 专用 upgrade.log。
func UpgradeError(msg string, fields ...zap.Field) {
	upgradeDual(zapcore.ErrorLevel, msg, fields...)
}

// SyncUpgrade 落盘升级日志（进程退出前调用）
func SyncUpgrade() {
	if upgradeLogger != nil {
		_ = upgradeLogger.Sync()
	}
}
