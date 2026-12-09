package ssl

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"strings"
	"testing"
	"time"
)

// 证书导入：PEM 拆分、证书/私钥匹配校验与元数据提取（纯逻辑，不落库）。

// makeSelfSignedPEM 生成自签名证书与私钥 PEM（RSA 或 EC）
func makeSelfSignedPEM(t *testing.T, cn string) (certPEM, keyPEM string) {
	t.Helper()
	var (
		pub  interface{}
		priv interface{}
	)
	if strings.Compare(cn, "ec.example.com") == 0 {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatalf("生成 EC 私钥失败: %v", err)
		}
		priv, pub = key, key.Public()
	} else {
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatalf("生成 RSA 私钥失败: %v", err)
		}
		priv, pub = key, key.Public()
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(42),
		Subject:      pkix.Name{CommonName: cn},
		DNSNames:     []string{cn},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, pub, priv)
	if err != nil {
		t.Fatalf("签发证书失败: %v", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatalf("序列化私钥失败: %v", err)
	}
	certPEM = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	keyPEM = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))
	return certPEM, keyPEM
}

func TestSplitKeyPairPEMSeparate(t *testing.T) {
	certPEM, keyPEM := makeSelfSignedPEM(t, "a.example.com")
	outCert, outKey, leaf, err := splitKeyPairPEM(certPEM, keyPEM)
	if err != nil {
		t.Fatalf("正常导入不应报错: %v", err)
	}
	if !strings.Contains(outCert, "BEGIN CERTIFICATE") || !strings.Contains(outKey, "PRIVATE KEY") {
		t.Fatal("应拆出证书链与私钥 PEM")
	}
	if strings.Compare(leaf.DNSNames[0], "a.example.com") != 0 {
		t.Fatalf("叶子证书域名错误: %v", leaf.DNSNames)
	}
	if got := domainsOfCert(leaf); len(got) != 1 || strings.Compare(got[0], "a.example.com") != 0 {
		t.Fatalf("域名提取错误: %v", got)
	}
	if got := keyTypeOfCert(leaf); strings.Compare(got, "2048") != 0 {
		t.Fatalf("RSA 密钥类型应为位数: %q", got)
	}
}

func TestSplitKeyPairPEMCombined(t *testing.T) {
	certPEM, keyPEM := makeSelfSignedPEM(t, "b.example.com")
	// 私钥在前、证书在后的混排粘贴也应可解析
	combined := keyPEM + certPEM
	_, _, _, err := splitKeyPairPEM(combined, "")
	if err != nil {
		t.Fatalf("混合粘贴应可解析: %v", err)
	}
}

func TestSplitKeyPairPEMKeyMismatch(t *testing.T) {
	certPEM, _ := makeSelfSignedPEM(t, "c.example.com")
	_, otherKey := makeSelfSignedPEM(t, "c-other.example.com")
	if _, _, _, err := splitKeyPairPEM(certPEM, otherKey); err == nil {
		t.Fatal("证书与私钥不匹配时应报错")
	}
}

func TestSplitKeyPairPEMMissingParts(t *testing.T) {
	certPEM, keyPEM := makeSelfSignedPEM(t, "d.example.com")
	if _, _, _, err := splitKeyPairPEM("", keyPEM); err == nil {
		t.Fatal("缺少证书时应报错")
	}
	if _, _, _, err := splitKeyPairPEM(certPEM, ""); err == nil {
		t.Fatal("缺少私钥时应报错")
	}
}

func TestSplitKeyPairPEMEncryptedKeyRejected(t *testing.T) {
	block := &pem.Block{Type: "ENCRYPTED PRIVATE KEY", Bytes: []byte{1, 2, 3}}
	if _, _, _, err := splitKeyPairPEM("", string(pem.EncodeToMemory(block))); err == nil {
		t.Fatal("加密私钥应被拒绝")
	}
	// 传统格式的 Proc-Type 加密头同样拒绝
	legacy := &pem.Block{
		Type:    "RSA PRIVATE KEY",
		Headers: map[string]string{"Proc-Type": "4,ENCRYPTED", "DEK-Info": "DES-EDE3-CBC,0000000000000000"},
		Bytes:   []byte{1, 2, 3},
	}
	if _, _, _, err := splitKeyPairPEM("", string(pem.EncodeToMemory(legacy))); err == nil {
		t.Fatal("传统加密私钥应被拒绝")
	}
}

func TestKeyTypeOfCertEC(t *testing.T) {
	certPEM, _ := makeSelfSignedPEM(t, "ec.example.com")
	block, _ := pem.Decode([]byte(certPEM))
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatalf("解析证书失败: %v", err)
	}
	if got := keyTypeOfCert(leaf); strings.Compare(got, "P-256") != 0 {
		t.Fatalf("EC 密钥类型应为曲线名: %q", got)
	}
}
