package logger

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 目录已存在但当前进程不可写时，MkdirAll 会误报成功；真实写入探测必须拒绝它，
// 否则日志文件打开失败会成为运行期才发现的一段断链。
func TestEnsureWritableLogDirRejectsExistingFile(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), `logs`)
	if err := os.WriteFile(blocked, []byte(`not a directory`), 0o600); err != nil {
		t.Fatalf(`准备阻断路径失败: %v`, err)
	}
	if err := ensureWritableLogDir(blocked); err == nil {
		t.Fatal(`已存在但不是目录的路径应探测失败`)
	}
}

// 可写目录探测后不能留下临时文件。
func TestEnsureWritableLogDirLeavesNoProbeFile(t *testing.T) {
	dir := t.TempDir()
	if err := ensureWritableLogDir(dir); err != nil {
		t.Fatalf(`可写目录探测失败: %v`, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), `.gopanel-writecheck-`) {
			t.Fatalf(`写权限探测留下临时文件: %s`, entry.Name())
		}
	}
}

// 仅文件输出但主日志文件不可打开时，必须降级为控制台而不是构造零 core 的静默 logger。
func TestFileOnlyOutputFallsBackToConsoleWhenMainLogUnavailable(t *testing.T) {
	dir := t.TempDir()
	blocked := filepath.Join(dir, defaultLogFile)
	if err := os.MkdirAll(blocked, 0o755); err != nil {
		t.Fatalf(`创建日志文件占位目录失败: %v`, err)
	}
	t.Setenv(EnvLogDir, dir)
	t.Setenv(EnvLogOutput, `file`)
	Init()
	defer Close()
	defer CloseDBInit()

	st := Status()
	if st.FileReady {
		t.Fatal(`主日志路径是目录时不应报告文件输出就绪`)
	}
	if strings.Compare(st.Output, `file`) != 0 || strings.Compare(st.Dir, dir) != 0 {
		t.Fatalf(`日志链路状态异常: %+v`, st)
	}
	Info(`降级控制台输出仍应可用`)
}
