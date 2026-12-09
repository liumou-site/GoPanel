package logger

import (
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/zap"
)

// SSH 守护专用日志：写入 ssh-guardian.log（与主日志同目录），追加语义保留历史。
func TestSSHGuardianLogWritesToDedicatedFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOPANEL_LOG_DIR", dir)
	t.Setenv("GOPANEL_LOG_OUTPUT", "file")
	Init()
	defer Close()

	if l := SSHGuardianLogger(); l == nil {
		t.Fatal("SSHGuardianLogger 不应为 nil")
	}
	SSHGuardianInfo(`守护监控循环已启动`, zap.Int(`interval`, 180))
	SSHGuardianWarn(`SSH 守护监控周期失败`, zap.String(`reason`, `boom`))
	SyncSSHGuardian()

	content := readFileOrFail(t, filepath.Join(dir, "ssh-guardian.log"))
	for _, want := range []string{`守护监控循环已启动`, `SSH 守护监控周期失败`, `boom`} {
		if !strings.Contains(content, want) {
			t.Fatalf("ssh-guardian.log 缺少内容 %q，实际: %s", want, content)
		}
	}
}

// SSH 守护专用日志与主日志各自独立：不同路径、不同写入器目标。
func TestSSHGuardianLogTargetIndependent(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOPANEL_LOG_DIR", dir)
	t.Setenv("GOPANEL_LOG_OUTPUT", "console,file")
	Init()
	defer Close()

	guard := openFileWriterTarget(sshGuardianLogPath())
	main := openFileWriterTarget(logFilePath())
	if guard == nil || main == nil {
		t.Fatal("文件日志目标不应为 nil")
	}
	if guard == main {
		t.Fatal("SSH 守护日志与主日志不应共用同一写入器")
	}
	if strings.Compare(guard.logPath, filepath.Join(dir, "ssh-guardian.log")) != 0 {
		t.Fatalf("SSH 守护日志路径错误: %s", guard.logPath)
	}
}
