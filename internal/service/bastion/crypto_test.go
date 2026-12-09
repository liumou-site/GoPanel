// crypto_test.go 堡垒机凭据加解密的对外契约（实现已下沉到 internal/secret）：
// 断言加解密闭环、密文格式、空值幂等、非法存量拒绝与跨用途隔离。
package bastion

import (
	"errors"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/secret"
)

func TestEncryptDecryptRoundtrip(t *testing.T) {
	plain := "S3cr3t-P@ss!"
	stored, err := EncryptCredential(plain)
	if err != nil {
		t.Fatalf("加密失败: %v", err)
	}
	if strings.Compare(stored, plain) == 0 || strings.Compare(stored, ``) == 0 {
		t.Fatal("加密结果不应为明文或空")
	}
	if !strings.HasPrefix(stored, `enc:v2:`) {
		t.Fatalf("加密结果应带 enc:v2: 前缀，实际 %q", stored)
	}
	got, err := DecryptCredential(stored)
	if err != nil {
		t.Fatalf("解密失败: %v", err)
	}
	if strings.Compare(got, plain) != 0 {
		t.Fatalf("解密结果不一致: 期望 %q 实际 %q", plain, got)
	}
}

func TestEncryptDecryptEmpty(t *testing.T) {
	stored, err := EncryptCredential(``)
	if err != nil || strings.Compare(stored, ``) != 0 {
		t.Fatalf("空值加密应返回空: %q %v", stored, err)
	}
	got, err := DecryptCredential(``)
	if err != nil || strings.Compare(got, ``) != 0 {
		t.Fatalf("空值解密应返回空: %q %v", got, err)
	}
}

// 非当前格式的存量一律报错，不做明文兜底。
func TestDecryptRejectsLegacyPlaintext(t *testing.T) {
	if _, err := DecryptCredential("plain-password"); !errors.Is(err, secret.ErrDecrypt) {
		t.Fatalf("未加密存量应返回 ErrDecrypt: %v", err)
	}
}

func TestEncryptionProducesDifferentCiphertexts(t *testing.T) {
	a, _ := EncryptCredential("same")
	b, _ := EncryptCredential("same")
	if strings.Compare(a, b) == 0 {
		t.Fatal("相同明文两次加密结果不应相同（随机 nonce）")
	}
}

// 跨用途隔离：堡垒机密文不能被 DNS 账号用途解开。
func TestBastionCipherIsolatedFromOtherContexts(t *testing.T) {
	stored, err := EncryptCredential("cross-check")
	if err != nil {
		t.Fatalf("加密失败: %v", err)
	}
	if _, err := secret.Decrypt(stored, secret.ContextDNSAccountCredential); err == nil {
		t.Fatal("堡垒机密文不应被其它用途解密")
	}
}
