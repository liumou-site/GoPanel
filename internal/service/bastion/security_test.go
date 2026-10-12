package bastion

import (
	"testing"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/secret"
)

// 安全码校验逻辑测试（setSecurityForTest 注入内存状态，不依赖数据库）。

func TestValidateSecurityCode(t *testing.T) {
	cases := []struct {
		code string
		ok   bool
	}{
		{"1234", true},
		{"", false},
		{"123", false}, // 过短
		{"abc", false}, // 过短
		{"x", false},   // 过短
		{"12345678901234567890123456789012345678901234567890123456789012345", false}, // 超长
		{"密码安全码测试", true},                                                            // 只约束字节长度（UTF-8 20 字节，合法）
		{"a-b_c.d", true},                                                            // 只约束长度，不限制字符集
	}
	for _, c := range cases {
		err := ValidateSecurityCode(c.code)
		if (err == nil) != c.ok {
			t.Errorf("ValidateSecurityCode(%q) = %v, 期望 ok=%v", c.code, err, c.ok)
		}
	}
}

func TestSecurityEnabledAndCode(t *testing.T) {
	ResetSecurityCache()
	setSecurityForTest(&securityPersist{Enabled: false, Salt: "", Hash: ""})
	if SecurityEnabled() {
		t.Fatal("未启用时 SecurityEnabled 应为 false")
	}
	if HasSecurityCode() {
		t.Fatal("未设置安全码时 HasSecurityCode 应为 false")
	}

	salt, _ := secret.GenerateSalt()
	hash, err := secret.HashSecurityCode("gate123", salt)
	if err != nil {
		t.Fatalf("计算安全码摘要失败: %v", err)
	}
	setSecurityForTest(&securityPersist{
		Enabled: true,
		Salt:    salt,
		Hash:    hash,
	})
	if !SecurityEnabled() {
		t.Fatal("启用后 SecurityEnabled 应为 true")
	}
	if !HasSecurityCode() {
		t.Fatal("设置后 HasSecurityCode 应为 true")
	}
	if !CheckSecurityCode("gate123") {
		t.Fatal("正确安全码应通过校验")
	}
	if CheckSecurityCode("wrong") {
		t.Fatal("错误安全码不应通过")
	}
	ResetSecurityCache()
}
