package logger

import (
	"testing"

	"go.uber.org/zap/zapcore"
)

// 终端默认 INFO、文件默认 DEBUG（级别按输出目标分离）。

func TestDefaultLevelsSplit(t *testing.T) {
	if level.Level() != zapcore.InfoLevel {
		t.Fatalf("终端级别默认应为 info，实际 %v", level.Level())
	}
	if fileLevel.Level() != zapcore.DebugLevel {
		t.Fatalf("文件级别默认应为 debug，实际 %v", fileLevel.Level())
	}
}

func TestEnvFileLevelParsedByInit(t *testing.T) {
	t.Setenv(EnvLogDir, t.TempDir())
	t.Setenv(EnvLogFileLevel, `warn`)
	Init()
	defer Close()
	if fileLevel.Level() != zapcore.WarnLevel {
		t.Fatalf("GOPANEL_LOG_FILE_LEVEL=warn 应使文件级别为 warn，实际 %v", fileLevel.Level())
	}
	// 文件级别不受终端级别影响
	if level.Level() != zapcore.InfoLevel {
		t.Fatalf("终端级别应保持默认 info，实际 %v", level.Level())
	}
}

func TestSetFileLevel(t *testing.T) {
	SetFileLevel(`error`)
	if fileLevel.Level() != zapcore.ErrorLevel {
		t.Fatalf("SetFileLevel(error) 后文件级别应为 error，实际 %v", fileLevel.Level())
	}
	// 非法取值忽略
	SetFileLevel(`bogus`)
	if fileLevel.Level() != zapcore.ErrorLevel {
		t.Fatalf("无效取值应被忽略，实际 %v", fileLevel.Level())
	}
}
