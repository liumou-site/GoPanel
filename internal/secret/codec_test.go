package secret

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

// 凭据加密为 AES-256-GCM（主密钥来自 GOPANEL_BASTION_KEY 或密钥文件）：
// 断言加解密闭环、域分离、空值幂等、密文格式与 key id，以及非法存量一律拒绝。

// useTestKey 把主密钥固定为测试值（避免污染与依赖本机密钥文件）。
func useTestKey(t *testing.T) {
	t.Helper()
	t.Setenv(EnvKey, testMasterKey)
	resetKeys()
	t.Cleanup(resetKeys)
}

// testContexts 全部已登记的密钥派生上下文。
var testContexts = []string{ContextBastionCredential, ContextDNSAccountCredential}

func TestEncryptDecryptRoundtrip(t *testing.T) {
	useTestKey(t)
	for _, ctx := range testContexts {
		plain := "S3cr3t-P@ss!"
		stored, err := Encrypt(plain, ctx)
		if err != nil {
			t.Fatalf("context %s 加密失败: %v", ctx, err)
		}
		if strings.Compare(stored, plain) == 0 || strings.Compare(stored, ``) == 0 {
			t.Fatal("加密结果不应为明文或空")
		}
		if !strings.HasPrefix(stored, cipherPrefix) {
			t.Fatalf("加密结果应带 %s 前缀，实际 %q", cipherPrefix, stored)
		}
		keyID, body := splitCipher(stored)
		if strings.Compare(keyID, ``) == 0 || strings.Compare(body, ``) == 0 {
			t.Fatalf("密文应包含 key id 与正文: %q", stored)
		}
		if strings.Compare(keyID, keyIDOf(testMasterKey)) != 0 {
			t.Fatalf("key id 应为当前主密钥指纹: %q", keyID)
		}
		got, err := Decrypt(stored, ctx)
		if err != nil {
			t.Fatalf("context %s 解密失败: %v", ctx, err)
		}
		if strings.Compare(got, plain) != 0 {
			t.Fatalf("解密结果不一致: 期望 %q 实际 %q", plain, got)
		}
	}
}

// 密钥域分离：一个用途的密文不可被另一个用途解开。
func TestContextSeparatesKeys(t *testing.T) {
	useTestKey(t)
	stored, err := Encrypt("same-plain", ContextBastionCredential)
	if err != nil {
		t.Fatalf("加密失败: %v", err)
	}
	if _, err := Decrypt(stored, ContextDNSAccountCredential); err == nil {
		t.Fatal("跨用途解密不应成功（密钥域分离）")
	}
	if _, err := Decrypt(stored, ``); err == nil {
		t.Fatal("未指定 context 时不应解密成功")
	}
}

func TestEncryptRejectsEmptyContext(t *testing.T) {
	useTestKey(t)
	if _, err := Encrypt("x", `  `); err == nil {
		t.Fatal("空 context 应拒绝加密")
	}
}

// 非当前格式的存量一律报错：没有明文兜底，也没有旧版本密文兼容。
func TestDecryptRejectsNonCiphertext(t *testing.T) {
	useTestKey(t)
	cases := []string{
		`plain-password`, // 早期明文
		`enc:v1:` + base64.StdEncoding.EncodeToString([]byte("legacy")), // 旧版本密文
		`enc:`,                 // 残缺前缀
		`ENV:V2:deadbeef:AAAA`, // 大小写不符
	}
	for _, stored := range cases {
		if _, err := Decrypt(stored, ContextBastionCredential); !errors.Is(err, ErrDecrypt) {
			t.Fatalf("非法密文 %q 应返回 ErrDecrypt: %v", stored, err)
		}
	}
}

// 前缀正确但结构残缺（缺 key id / 缺正文）同样必须失败。
func TestDecryptRejectsMalformedCipher(t *testing.T) {
	useTestKey(t)
	for _, stored := range []string{cipherPrefix, cipherPrefix + `deadbeef`, cipherPrefix + `:body`} {
		if _, err := Decrypt(stored, ContextBastionCredential); !errors.Is(err, ErrDecrypt) {
			t.Fatalf("残缺密文 %q 应返回 ErrDecrypt: %v", stored, err)
		}
	}
}

// 密钥不匹配时必须失败，而不是返回乱码。
func TestDecryptWithUnknownKeyID(t *testing.T) {
	useTestKey(t)
	_, err := Decrypt(cipherPrefix+`deadbeefdeadbeef:`+base64.StdEncoding.EncodeToString([]byte("xx")),
		ContextBastionCredential)
	if err == nil {
		t.Fatal("未知 key id 的密文应解密失败")
	}
}

// 密文被篡改（正文改一个字节）应因 GCM 认证失败而拒绝。
func TestDecryptRejectsTamperedBody(t *testing.T) {
	useTestKey(t)
	stored, err := Encrypt("tamper-me", ContextBastionCredential)
	if err != nil {
		t.Fatalf("加密失败: %v", err)
	}
	keyID, body := splitCipher(stored)
	raw, err := base64.StdEncoding.DecodeString(body)
	if err != nil {
		t.Fatalf("解码密文失败: %v", err)
	}
	raw[len(raw)-1] ^= 0xff
	tampered := cipherPrefix + keyID + `:` + base64.StdEncoding.EncodeToString(raw)
	if _, err := Decrypt(tampered, ContextBastionCredential); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("篡改后的密文应返回 ErrDecrypt: %v", err)
	}
}

func TestEncryptDecryptEmpty(t *testing.T) {
	useTestKey(t)
	stored, err := Encrypt(``, ContextBastionCredential)
	if err != nil || strings.Compare(stored, ``) != 0 {
		t.Fatalf("空值加密应返回空: %q %v", stored, err)
	}
	got, err := Decrypt(``, ContextBastionCredential)
	if err != nil || strings.Compare(got, ``) != 0 {
		t.Fatalf("空值解密应返回空: %q %v", got, err)
	}
}

func TestEncryptionProducesDifferentCiphertexts(t *testing.T) {
	useTestKey(t)
	a, _ := Encrypt("same", ContextBastionCredential)
	b, _ := Encrypt("same", ContextBastionCredential)
	if strings.Compare(a, b) == 0 {
		t.Fatal("相同明文两次加密结果不应相同（随机 nonce）")
	}
}
