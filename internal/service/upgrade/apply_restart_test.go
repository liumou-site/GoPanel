package upgrade

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// apply_restart_test.go 待替换升级包的落地与原地重启（服务已安装/已运行环境的更新路径）。

// fakeBinary 写入一个能通过 verifyDownloaded 校验的假二进制（ELF 头 + ≥1MB）。
func fakeBinary(t *testing.T, path, marker string) {
	t.Helper()
	body := make([]byte, minBinarySize+1024)
	copy(body, []byte{0x7f, 'E', 'L', 'F'})
	copy(body[16:], marker)
	if err := os.WriteFile(path, body, 0o755); err != nil {
		t.Fatal(err)
	}
}

func bodyOf(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", path, err)
	}
	return string(data[:64])
}

// withFakeExe 把 ExecutablePath 指向临时目录中的假二进制并注册恢复。
func withFakeExe(t *testing.T, marker string) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "GoPanel")
	fakeBinary(t, exe, marker)
	executablePathHook = func() string { return exe }
	t.Cleanup(func() { executablePathHook = nil })
	return exe
}

func TestApplyPendingAndRestartWithoutPending(t *testing.T) {
	withFakeExe(t, `old-version`)
	execPath := ``
	execSelfHook = func(exe string) error { execPath = exe; return nil }
	t.Cleanup(func() { execSelfHook = nil })

	if ApplyPendingAndRestart() {
		t.Fatal("无待替换升级包时应返回 false")
	}
	if strings.Compare(execPath, ``) != 0 {
		t.Fatal("无升级包不应触发重启")
	}
}

func TestApplyPendingAndRestartSwapsAndExecs(t *testing.T) {
	exe := withFakeExe(t, `old-version`)
	pending := filepath.Join(filepath.Dir(exe), pendingFileName)
	fakeBinary(t, pending, `new-version`)
	newBody := bodyOf(t, pending)
	execPath := ``
	execSelfHook = func(exe string) error { execPath = exe; return nil }
	t.Cleanup(func() { execSelfHook = nil })

	if !ApplyPendingAndRestart() {
		t.Fatal("存在升级包时应完成替换并返回 true")
	}
	// exec 必须用替换目标路径（安装路径），而不是替换后才解析的 /proc/self/exe
	//（后者会跟随旧 inode 指向备份文件，导致重启回旧版本）
	if strings.Compare(execPath, exe) != 0 {
		t.Fatalf("应 exec 安装路径 %q，实际 %q", exe, execPath)
	}
	// 新版本已就位、旧版本备份、升级包消失
	if got := bodyOf(t, exe); strings.Compare(got, newBody) != 0 {
		t.Fatal("程序文件应替换为升级包内容")
	}
	if _, err := os.Stat(exe + backupSuffix); err != nil {
		t.Fatalf("旧版本应备份为 .bak: %v", err)
	}
	if _, err := os.Stat(pending); !os.IsNotExist(err) {
		t.Fatal("替换后升级包应消失")
	}
}

func TestApplyPendingAndRestartExecFailureContinues(t *testing.T) {
	exe := withFakeExe(t, `old-version`)
	pending := filepath.Join(filepath.Dir(exe), pendingFileName)
	fakeBinary(t, pending, `new-version`)
	newBody := bodyOf(t, pending)
	execSelfHook = func(string) error { return errors.New("exec 模拟失败") }
	t.Cleanup(func() { execSelfHook = nil })

	if ApplyPendingAndRestart() {
		t.Fatal("exec 失败时应返回 false 让调用方按旧版本继续启动")
	}
	// 磁盘替换已生效：下次重启即运行新版本
	if got := bodyOf(t, exe); strings.Compare(got, newBody) != 0 {
		t.Fatal("exec 失败不应回滚磁盘替换")
	}
}

func TestRestartProcessAppliesPendingBeforeExec(t *testing.T) {
	if strings.Compare(runtime.GOOS, `linux`) != 0 {
		t.Skip("进程内自重启仅 Linux 支持")
	}
	exe := withFakeExe(t, `old-version`)
	pending := filepath.Join(filepath.Dir(exe), pendingFileName)
	fakeBinary(t, pending, `new-version`)
	newBody := bodyOf(t, pending)
	execPath := ``
	execSelfHook = func(exe string) error { execPath = exe; return errors.New("停止于 exec 前") }
	t.Cleanup(func() { execSelfHook = nil })

	// RestartProcess 内部先落盘替换再 exec：一次重启即运行新版本
	_ = RestartProcess()
	if strings.Compare(execPath, exe) != 0 {
		t.Fatalf("RestartProcess 应 exec 安装路径 %q，实际 %q", exe, execPath)
	}
	if got := bodyOf(t, exe); strings.Compare(got, newBody) != 0 {
		t.Fatal("重启前应先完成升级包替换")
	}
}

func TestApplyPendingInvalidPendingIgnored(t *testing.T) {
	exe := withFakeExe(t, `old-version`)
	pending := filepath.Join(filepath.Dir(exe), pendingFileName)
	// 非 ELF 内容（如错误页/文本）不构成有效升级包
	if err := os.WriteFile(pending, []byte("<html>404</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if ApplyPending() {
		t.Fatal("无效升级包应被忽略")
	}
	if _, err := os.Stat(exe); err != nil {
		t.Fatal("当前程序不应被替换")
	}
}
