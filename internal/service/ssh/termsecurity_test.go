// termsecurity_test.go 宿主机终端安全码：首次设置、改码验旧码、强制重置、
// 清除回落白名单，以及会话门禁与失败限速的语义。
package ssh

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go.uber.org/goleak"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/secret"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// TestMain 固定主密钥为环境变量：安全码只存摘要，摘要计算依赖主密钥。
// 同时接入 goleak：终端桥接的双向泵接、保活与会话监控都会起协程，
// 测试结束时残留的 goroutine 会让本包测试直接失败。
func TestMain(m *testing.M) {
	_ = os.Setenv(secret.EnvKey, `gopanel-ssh-termsecurity-test-key`)
	goleak.VerifyTestMain(m)
}

// newTermSecurityTestDB 准备一个带 KV 表的临时库（安全码落在 gopanel_kv）。
func newTermSecurityTestDB(t *testing.T) {
	t.Helper()
	dbPath := filepath.ToSlash(filepath.Join(t.TempDir(), "termsecurity.db"))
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
	ClearTerminalGate()
}

// TestTerminalSecurityLifecycle 安全码全生命周期：
// 未设置 → 首次设置 → 校验 → 改码必须验旧码 → 强制重置 → 清除。
func TestTerminalSecurityLifecycle(t *testing.T) {
	newTermSecurityTestDB(t)

	// 未设置：任何码都不通过，状态如实为「未设置」
	if TerminalSecurityHasCode() {
		t.Fatal("初始状态不应有安全码")
	}
	if err := VerifyTerminalSecurityCode(`1234`); !errors.Is(err, ErrTerminalSecurityNotSet) {
		t.Fatalf("未设置时应返回 ErrTerminalSecurityNotSet，实际 %v", err)
	}

	// 长度约束（3 位 / 65 位）
	if _, err := SetTerminalSecurityCode(`123`, ``); !errors.Is(err, ErrTerminalSecurityInvalid) {
		t.Fatalf("3 位安全码应被拒绝，实际 %v", err)
	}
	if _, err := SetTerminalSecurityCode(repeat(`a`, 65), ``); !errors.Is(err, ErrTerminalSecurityInvalid) {
		t.Fatalf("65 位安全码应被拒绝，实际 %v", err)
	}

	// 首次设置：无需旧码
	view, err := SetTerminalSecurityCode(`first-code`, ``)
	if err != nil {
		t.Fatalf("首次设置失败: %v", err)
	}
	if !view.HasCode || view.UpdatedAt <= 0 {
		t.Fatalf("设置结果异常: %+v", view)
	}
	if !TerminalSecurityHasCode() {
		t.Fatal("设置后应查询到安全码")
	}
	if err := VerifyTerminalSecurityCode(`first-code`); err != nil {
		t.Fatalf("正确安全码应通过: %v", err)
	}
	if err := VerifyTerminalSecurityCode(`wrong-code`); !errors.Is(err, ErrTerminalSecurityWrong) {
		t.Fatalf("错误安全码应返回 ErrTerminalSecurityWrong，实际 %v", err)
	}

	// 改码：旧码错误（含空旧码）一律拒绝
	if _, err := SetTerminalSecurityCode(`second-code`, `wrong-code`); !errors.Is(err, ErrTerminalSecurityWrong) {
		t.Fatalf("旧码错误应被拒绝，实际 %v", err)
	}
	if _, err := SetTerminalSecurityCode(`second-code`, ``); !errors.Is(err, ErrTerminalSecurityWrong) {
		t.Fatalf("空旧码应被拒绝，实际 %v", err)
	}
	// 旧码正确才允许改
	if _, err = SetTerminalSecurityCode(`second-code`, `first-code`); err != nil {
		t.Fatalf("旧码正确应允许改码: %v", err)
	}
	if err := VerifyTerminalSecurityCode(`first-code`); !errors.Is(err, ErrTerminalSecurityWrong) {
		t.Fatalf("改码后旧安全码应立即失效，实际 %v", err)
	}
	if err := VerifyTerminalSecurityCode(`second-code`); err != nil {
		t.Fatalf("新安全码应生效: %v", err)
	}

	// 命令行式强制重置：跳过旧码（持有服务器权限的场景）
	if _, err := SetTerminalSecurityCodeForced(`third-code`); err != nil {
		t.Fatalf("强制重置失败: %v", err)
	}
	if err := VerifyTerminalSecurityCode(`third-code`); err != nil {
		t.Fatalf("强制重置后的安全码应生效: %v", err)
	}

	// 清除：回到「未设置」，此时终端只认 IP 白名单
	if err := ResetTerminalSecurity(); err != nil {
		t.Fatalf("清除安全码失败: %v", err)
	}
	if TerminalSecurityHasCode() {
		t.Fatal("清除后不应再有安全码")
	}
	if err := VerifyTerminalSecurityCode(`third-code`); !errors.Is(err, ErrTerminalSecurityNotSet) {
		t.Fatalf("清除后应返回 ErrTerminalSecurityNotSet，实际 %v", err)
	}
	// 幂等：重复清除不报错
	if err := ResetTerminalSecurity(); err != nil {
		t.Fatalf("重复清除应幂等: %v", err)
	}
}

// TestTerminalSecurityGateSession 会话门禁：通过后 30 分钟内免输；
// 安全码一旦变更（含另一进程改库），旧会话标记立即失效。
func TestTerminalSecurityGateSession(t *testing.T) {
	newTermSecurityTestDB(t)
	if _, err := SetTerminalSecurityCode(`gate-code`, ``); err != nil {
		t.Fatalf("设置安全码失败: %v", err)
	}

	const session = `user:1`
	if TerminalSecurityPassed(session) {
		t.Fatal("未校验过安全码的会话不应放行")
	}
	MarkTerminalGatePassed(session)
	if !TerminalSecurityPassed(session) {
		t.Fatal("通过校验的会话应放行")
	}
	if TerminalSecurityPassed(`user:2`) {
		t.Fatal("其它会话不应被顺带放行")
	}

	// 安全码变更 → 会话标记版本不再匹配 → 立即失效
	if _, err := SetTerminalSecurityCode(`gate-code-2`, `gate-code`); err != nil {
		t.Fatalf("改码失败: %v", err)
	}
	if TerminalSecurityPassed(session) {
		t.Fatal("安全码变更后旧会话标记应失效")
	}
	MarkTerminalGatePassed(session)
	if !TerminalSecurityPassed(session) {
		t.Fatal("重新校验后应再次放行")
	}

	// 清除安全码 → 不再存在「安全码通道」，会话标记无从放行
	if err := ResetTerminalSecurity(); err != nil {
		t.Fatalf("清除安全码失败: %v", err)
	}
	if TerminalSecurityPassed(session) {
		t.Fatal("未设置安全码时不应存在安全码通道")
	}
}

// TestTerminalAttemptThrottle 失败限速：达到上限即锁定，成功一次清零。
func TestTerminalAttemptThrottle(t *testing.T) {
	newTermSecurityTestDB(t)
	const key = `user:1@192.0.2.10`

	for i := 0; i < terminalAttemptLimit-1; i++ {
		NoteTerminalAttempt(key, false)
	}
	if TerminalAttemptBlocked(key) {
		t.Fatalf("未达 %d 次不应锁定", terminalAttemptLimit)
	}
	NoteTerminalAttempt(key, false)
	if !TerminalAttemptBlocked(key) {
		t.Fatalf("达到 %d 次应锁定", terminalAttemptLimit)
	}
	if remain := TerminalAttemptRemain(key); remain <= 0 {
		t.Fatalf("锁定剩余时间应大于 0，实际 %d", remain)
	}
	// 成功一次即清零（重置密码后重新输入的正确路径）
	NoteTerminalAttempt(key, true)
	if TerminalAttemptBlocked(key) {
		t.Fatal("校验成功后应解除锁定")
	}
	// 其它来源不受影响
	if TerminalAttemptBlocked(`user:2@192.0.2.10`) {
		t.Fatal("锁定不应波及其它来源")
	}
}

// repeat 生成重复字符串（测试用）。
func repeat(value string, count int) string {
	out := make([]byte, 0, count)
	for i := 0; i < count; i++ {
		out = append(out, value...)
	}
	return string(out)
}
