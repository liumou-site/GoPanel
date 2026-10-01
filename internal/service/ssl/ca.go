// ca.go 面板内置私有 CA：用于为内网站点生成受信任的自签证书。
//
// 与 Caddy 的 `tls internal` 不同，本 CA 由面板自己托管密钥与根证书：
//   - 根证书可下载并导入浏览器 / 操作系统信任区，从而消除内网站点的证书告警；
//   - 站点证书由面板签发与续期，可查看有效期、指纹与覆盖域名。
package ssl

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	// caCommonName 私有 CA 的证书主体名
	caCommonName = `GoPanel Private CA`
	// caValidityDays CA 有效期（10 年，避免频繁轮换）
	caValidityDays = 3650
	// caCertFile / caKeyFile CA 文件相对 data 目录的路径
	caCertFile = `data/ssl/ca.crt`
	caKeyFile  = `data/ssl/ca.key`
)

// 由 CA 签发的站点证书有效期（1 年）
const leafValidityDays = 365

var (
	caMu   sync.Mutex
	caPair *keyPair
)

// keyPair CA 的密钥与证书
type keyPair struct {
	cert *x509.Certificate // 已解析的 CA 根证书
	key  *rsa.PrivateKey   // CA 私钥
	pem  []byte            // CA 根证书 PEM 原文（拼接证书链用）
}

// CADir CA 文件所在目录（相对当前工作目录）
func CADir() string { return filepath.Dir(caCertFile) }

// CAPath 根证书文件路径（供前端下载）
func CAPath() string { return caCertFile }

// EnsureCA 确保私有 CA 已生成，返回可用的 CA 密钥对（进程内缓存）
func EnsureCA() (*keyPair, error) {
	caMu.Lock()
	defer caMu.Unlock()
	if caPair != nil {
		return caPair, nil
	}
	pair, err := loadCA()
	if err == nil {
		caPair = pair
		return pair, nil
	}
	pair, err = generateCA()
	if err != nil {
		return nil, err
	}
	caPair = pair
	return pair, nil
}

// CACertPEM 返回根证书 PEM（不存在时自动生成）
func CACertPEM() ([]byte, error) {
	pair, err := EnsureCA()
	if err != nil {
		return nil, err
	}
	return pair.pem, nil
}

// ResetCA 清空进程内缓存（重新生成 CA 后调用）
func ResetCA() {
	caMu.Lock()
	caPair = nil
	caMu.Unlock()
}

// loadCA 从磁盘读取 CA 密钥对
func loadCA() (*keyPair, error) {
	certPEM, err := os.ReadFile(caCertFile)
	if err != nil {
		return nil, err
	}
	keyPEM, err := os.ReadFile(caKeyFile)
	if err != nil {
		return nil, err
	}
	cert, err := parseCertificate(certPEM)
	if err != nil {
		return nil, err
	}
	key, err := parsePrivateKey(keyPEM)
	if err != nil {
		return nil, err
	}
	return &keyPair{cert: cert, key: key, pem: certPEM}, nil
}

// generateCA 生成自签根证书并落盘
func generateCA() (*keyPair, error) {
	key, err := rsa.GenerateKey(rand.Reader, 4096)
	if err != nil {
		return nil, fmt.Errorf(`生成 CA 密钥失败: %w`, err)
	}
	serial, err := randomSerial()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	tpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   caCommonName,
			Organization: []string{`GoPanel`},
		},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.AddDate(0, 0, caValidityDays),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            0,
		MaxPathLenZero:        true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return nil, fmt.Errorf(`签发 CA 证书失败: %w`, err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: `CERTIFICATE`, Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: `RSA PRIVATE KEY`, Bytes: x509.MarshalPKCS1PrivateKey(key)})
	if err := os.MkdirAll(CADir(), 0o700); err != nil {
		return nil, err
	}
	if err := writeFile(caKeyFile, keyPEM, 0o600); err != nil {
		return nil, err
	}
	if err := writeFile(caCertFile, certPEM, 0o644); err != nil {
		return nil, err
	}
	return &keyPair{cert: cert, key: key, pem: certPEM}, nil
}

// issueLeaf 由 CA 签发站点证书（server 用途，支持多域名与通配符）
func issueLeaf(domains []string, keyType, serialHex string, validDays int) (certPEM, keyPEM []byte, cert *x509.Certificate, key *rsa.PrivateKey, err error) {
	ca, err := EnsureCA()
	if err != nil {
		return nil, nil, nil, nil, err
	}
	bits := ParseKeyType(keyType)
	key, err = rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf(`生成站点密钥失败: %w`, err)
	}
	serial, err := serialFromHex(serialHex)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	if serial == nil {
		if serial, err = randomSerial(); err != nil {
			return nil, nil, nil, nil, err
		}
	}
	now := time.Now()
	tpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   domains[0],
			Organization: []string{`GoPanel`},
		},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.AddDate(0, 0, validDays),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              domains,
		// 同时写入 IP SAN：域名填 IP 时浏览器按 SAN 校验
		IPAddresses: parseIPs(domains),
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, ca.cert, &key.PublicKey, ca.key)
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf(`签发站点证书失败: %w`, err)
	}
	cert, err = x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	// 证书链 = 站点证书 + 根证书，便于客户端（如 Caddy）直接引用
	certPEM = append(pem.EncodeToMemory(&pem.Block{Type: `CERTIFICATE`, Bytes: der}), ca.pem...)
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: `RSA PRIVATE KEY`, Bytes: x509.MarshalPKCS1PrivateKey(key)})
	return certPEM, keyPEM, cert, key, nil
}
