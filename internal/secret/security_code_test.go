package secret

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 安全码摘要使用与凭据加密相同的主密钥（独立 context），主密钥不可用时直接报错。

func TestGenerateSalt(t *testing.T) {
	a, err := GenerateSalt()
	if err != nil || strings.Compare(a, ``) == 0 {
		t.Fatalf("生成盐失败: %q %v", a, err)
	}
	b, _ := GenerateSalt()
	if strings.Compare(a, b) == 0 {
		t.Fatal("两次生成的盐不应相同")
	}
}

func TestHashAndVerifySecurityCode(t *testing.T) {
	useTestKey(t)
	salt, err := GenerateSalt()
	if err != nil {
		t.Fatalf("生成盐失败: %v", err)
	}
	hash, err := HashSecurityCode("code123", salt)
	if err != nil {
		t.Fatalf("计算摘要失败: %v", err)
	}
	if strings.Compare(hash, ``) == 0 || strings.Compare(hash, "code123") == 0 {
		t.Fatal("哈希不应为空或等于明文")
	}
	// 同盐同码 → 结果稳定（本地门禁依赖该确定性）
	if again, _ := HashSecurityCode("code123", salt); strings.Compare(again, hash) != 0 {
		t.Fatal("相同输入应得到相同摘要")
	}
	if !VerifySecurityCode("code123", salt, hash) {
		t.Fatal("正确安全码应校验通过")
	}
	if VerifySecurityCode("wrong", salt, hash) {
		t.Fatal("错误安全码不应通过")
	}
	other, _ := HashSecurityCode("code123", salt+`x`)
	if strings.Compare(other, hash) == 0 {
		t.Fatal("不同盐应得到不同摘要")
	}
}

// 换主密钥后既有安全码摘要不再匹配（无历史口径兜底）。
func TestSecurityCodeDependsOnMasterKey(t *testing.T) {
	useTestKey(t)
	salt, _ := GenerateSalt()
	hash, err := HashSecurityCode("code123", salt)
	if err != nil {
		t.Fatalf("计算摘要失败: %v", err)
	}
	t.Setenv(EnvKey, "another-master-key")
	resetKeys()
	if VerifySecurityCode("code123", salt, hash) {
		t.Fatal("更换主密钥后旧摘要不应校验通过")
	}
}

// 主密钥不可用（环境变量为空且密钥文件不可写）时摘要必须报错。
func TestHashSecurityCodeFailsWithoutMasterKey(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "blocked")
	if err := os.WriteFile(blocked, []byte("x"), 0o600); err != nil {
		t.Fatalf("准备阻塞文件失败: %v", err)
	}
	// 父路径是普通文件 → 密钥文件无法创建，主密钥不可用
	useKeyFileEnv(t, filepath.Join(blocked, "master.key"))
	if _, err := HashSecurityCode("code123", "salt"); err == nil {
		t.Fatal("主密钥不可用时摘要应报错")
	}
	if VerifySecurityCode("code123", "salt", "hash") {
		t.Fatal("主密钥不可用时校验应返回 false")
	}
}

func TestVerifySecurityCodeRejectsEmptyArgs(t *testing.T) {
	useTestKey(t)
	salt, _ := GenerateSalt()
	hash, _ := HashSecurityCode("code123", salt)
	cases := []struct{ code, salt, hash string }{
		{``, salt, hash},
		{"code123", ``, hash},
		{"code123", salt, ``},
	}
	for _, c := range cases {
		if VerifySecurityCode(c.code, c.salt, c.hash) {
			t.Fatalf("空参数不应校验通过: %+v", c)
		}
	}
	if !strings.HasPrefix(hash, `=`) && len(hash) < 16 {
		t.Fatalf("摘要长度异常: %q", hash)
	}
}
