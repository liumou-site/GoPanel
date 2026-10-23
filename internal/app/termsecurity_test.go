// termsecurity_test.go 宿主机终端安全码重置命令行（-rsc）：
// 参数解析、环境变量兜底、清除与指定重置的实际落库效果。
package app

import (
	"path/filepath"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/secret"
	sshs "cnb.cool/liumou178/GoPanel/internal/service/ssh"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// newResetSecurityTestDB 准备临时库并固定主密钥（安全码摘要依赖主密钥）。
func newResetSecurityTestDB(t *testing.T) {
	t.Helper()
	t.Setenv(secret.EnvKey, `gopanel-app-termsecurity-test-key`)
	// 重置密钥缓存：同进程内别的用例可能已经解析过（那时环境变量尚未设置）
	secret.SetKeyFile(secret.DefaultKeyFile)

	dbPath := filepath.ToSlash(filepath.Join(t.TempDir(), "app-termsecurity.db"))
	db, err := store.Open(config.DB{Type: "sqlite", Database: dbPath})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)
	if err := store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	sshs.ClearTerminalGate()
}

// TestParseArgsResetSecurityCode -rsc 的四种写法与「未涉及」分支。
func TestParseArgsResetSecurityCode(t *testing.T) {
	cases := []struct {
		name  string
		args  []string
		want  bool
		value string
	}{
		{`裸 -rsc 清除`, []string{`-rsc`}, true, ``},
		{`-rsc=<新码>`, []string{`-rsc=my-code-1`}, true, `my-code-1`},
		{`裸词 rsc`, []string{`rsc`}, true, ``},
		{`长别名带值`, []string{`-reset-security-code=abc12345`}, true, `abc12345`},
		{`无关参数`, []string{`-version`}, false, ``},
	}
	for _, tc := range cases {
		opts := parseArgs(tc.args)
		if opts.resetCode != tc.want {
			t.Errorf("%s: resetCode = %v, want %v", tc.name, opts.resetCode, tc.want)
		}
		if opts.resetCodeValue != tc.value {
			t.Errorf("%s: resetCodeValue = %q, want %q", tc.name, opts.resetCodeValue, tc.value)
		}
	}
}

// TestTerminalSecurityResetFromEnv 环境变量兜底与命令行优先级。
func TestTerminalSecurityResetFromEnv(t *testing.T) {
	t.Setenv(envResetSecurityCode, ``)
	if terminalSecurityResetRequested(cliOptions{}) {
		t.Fatal("未设置环境变量时不应触发重置")
	}
	t.Setenv(envResetSecurityCode, `1`)
	if !terminalSecurityResetRequested(cliOptions{}) {
		t.Fatal("环境变量为真值时应触发重置")
	}
	if opts := terminalSecurityResetOptionsOf(cliOptions{}); opts.code != `` {
		t.Fatalf("真值环境变量应表示清除，实际 %q", opts.code)
	}
	t.Setenv(envResetSecurityCode, `env-code-1`)
	if opts := terminalSecurityResetOptionsOf(cliOptions{}); opts.code != `env-code-1` {
		t.Fatalf("非真值环境变量应作为新安全码，实际 %q", opts.code)
	}
	// 命令行优先
	opts := terminalSecurityResetOptionsOf(cliOptions{resetCodeValue: `cli-code-1`})
	if opts.code != `cli-code-1` {
		t.Fatalf("命令行应优先于环境变量，实际 %q", opts.code)
	}
}

// TestRunTerminalSecurityReset 清除 / 指定重置 / 非法长度三种结局。
func TestRunTerminalSecurityReset(t *testing.T) {
	newResetSecurityTestDB(t)
	if _, err := sshs.SetTerminalSecurityCodeForced(`initial-code`); err != nil {
		t.Fatalf("预置安全码失败: %v", err)
	}

	// 1) 清除：回到「未设置」，终端回落 IP 白名单
	if code := runTerminalSecurityReset(terminalSecurityResetOptions{}); code != 0 {
		t.Fatalf("清除应成功，退出码 %d", code)
	}
	if sshs.TerminalSecurityHasCode() {
		t.Fatal("清除后不应再有安全码")
	}

	// 2) 指定重置：无需旧码即可覆盖（操作者已持有服务器权限）
	if code := runTerminalSecurityReset(terminalSecurityResetOptions{code: `cli-code-1`}); code != 0 {
		t.Fatalf("指定重置应成功，退出码 %d", code)
	}
	if err := sshs.VerifyTerminalSecurityCode(`cli-code-1`); err != nil {
		t.Fatalf("重置后的安全码应可用: %v", err)
	}

	// 3) 非法长度：如实失败（脚本必须能感知）
	if code := runTerminalSecurityReset(terminalSecurityResetOptions{code: `ab`}); code != 1 {
		t.Fatalf("过短安全码应失败并返回 1，实际 %d", code)
	}
}

// TestTerminalSecurityResetWithoutConfig 配置不可读时如实失败（不静默成功）：
// 本命令会被脚本与自动化调用，退出码必须能反映「其实什么都没做成」。
func TestTerminalSecurityResetWithoutConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), `missing.toml`)
	if code := runTerminalSecurityResetCommand(path, terminalSecurityResetOptions{}); code != 1 {
		t.Fatalf("配置不可读时应返回 1，实际 %d", code)
	}
}
