package bastion

import (
	"errors"
	"testing"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/secret"
)

// gate 为内存会话级安全码门禁：仅当安全码防护启用时生效，
// 每个用例独立 token 且显式启用防护。

func TestGateInitiallyRequired(t *testing.T) {
	enableSecurityForGateTest(t)
	token := "t-1"
	if !GateRequired(token) {
		t.Fatal("未校验时应要求安全码")
	}
	if GateVerified(token) {
		t.Fatal("未校验时不应标记为已验证")
	}
}

func TestMarkGatePassedThenRequired(t *testing.T) {
	enableSecurityForGateTest(t)
	token := "t-2"
	if err := RequireGate(token); err == nil {
		t.Fatal("未校验时应拦截")
	}
	MarkGatePassed(token)
	if GateRequired(token) {
		t.Fatal("已校验后不应再要求安全码")
	}
	if !GateVerified(token) {
		t.Fatal("已校验后应标记为已验证")
	}
	if err := RequireGate(token); err != nil {
		t.Fatalf("已校验后放行，实际 %v", err)
	}
}

func TestRequireGateError(t *testing.T) {
	enableSecurityForGateTest(t)
	err := RequireGate("t-3")
	if err == nil {
		t.Fatal("应返回错误")
	}
	if !errors.Is(err, ErrSecurityCodeRequired) {
		t.Fatalf("应返回 ErrSecurityCodeRequired，实际 %v", err)
	}
}

func TestGateTokensIsolated(t *testing.T) {
	enableSecurityForGateTest(t)
	MarkGatePassed("t-a")
	if !GateRequired("t-b") {
		t.Fatal("不同 token 不应共享校验状态（t-b 仍应要求校验）")
	}
	if !GateVerified("t-a") {
		t.Fatal("已校验 token 应保持状态")
	}
}

func TestGateDisabledAllowsAll(t *testing.T) {
	ResetSecurityCache()
	setSecurityForTest(&securityPersist{Enabled: false})
	if GateRequired("anything") {
		t.Fatal("防护关闭时不应要求安全码")
	}
	if err := RequireGate("anything"); err != nil {
		t.Fatalf("防护关闭时应放行，实际 %v", err)
	}
	ResetSecurityCache()
}

// enableSecurityForGateTest 启用安全码防护（内存注入，避免 DB 依赖）。
func enableSecurityForGateTest(t *testing.T) {
	t.Helper()
	ResetSecurityCache()
	salt, err := secret.GenerateSalt()
	if err != nil {
		t.Fatalf("生成盐失败: %v", err)
	}
	hash, err := secret.HashSecurityCode("gate123", salt)
	if err != nil {
		t.Fatalf("计算安全码摘要失败: %v", err)
	}
	setSecurityForTest(&securityPersist{
		Enabled: true,
		Salt:    salt,
		Hash:    hash,
	})
	t.Cleanup(func() { ResetSecurityCache() })
}
