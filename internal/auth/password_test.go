package auth

import (
	"strings"
	"testing"
)

// 密码算法回归测试（bcrypt）。

func TestHashAndCheckPassword(t *testing.T) {
	hash, err := HashPassword(`admin123`)
	if err != nil {
		t.Fatalf("HashPassword 失败: %v", err)
	}
	if strings.Compare(hash, ``) == 0 {
		t.Fatal("哈希不应为空")
	}
	if strings.Compare(hash, `admin123`) == 0 {
		t.Fatal("哈希不应等于明文")
	}
	if !CheckPassword(`admin123`, hash) {
		t.Fatal("正确密码应通过校验")
	}
	if CheckPassword(`wrong-password`, hash) {
		t.Fatal("错误密码不应通过校验")
	}
}

func TestHashPasswordSaltsEachCall(t *testing.T) {
	h1, err := HashPassword(`same-password`)
	if err != nil {
		t.Fatalf("HashPassword 失败: %v", err)
	}
	h2, err := HashPassword(`same-password`)
	if err != nil {
		t.Fatalf("HashPassword 失败: %v", err)
	}
	if strings.Compare(h1, h2) == 0 {
		t.Fatal("同一密码两次哈希应不同（内嵌随机盐）")
	}
	if !CheckPassword(`same-password`, h1) || !CheckPassword(`same-password`, h2) {
		t.Fatal("两个哈希都应能校验原密码")
	}
}

func TestCheckPasswordRejectsBadHash(t *testing.T) {
	// 空哈希
	if CheckPassword(`x`, ``) {
		t.Fatal("空哈希应拒绝")
	}
	// 非 bcrypt 格式（历史遗留 SHA256 十六进制串）必须拒绝，不允许静默通过
	legacy := "71fca94fea8bc5e9b3dbc7b1979be5beb804dadbfac1aabbda5e7b8c4f8482cc"
	if CheckPassword(`mypass`, legacy) {
		t.Fatal("非 bcrypt 哈希应拒绝")
	}
}
