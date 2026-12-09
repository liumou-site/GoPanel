// Package tlscert 面板自用 TLS 证书：自建 CA 签发、幂等换发与热加载。
//
// [server] tls_enable 开启后，面板端口直出 HTTPS。默认证书由本包生成：
// 首次启动自建 CA（data/tls/ca.crt / ca.key）并用它签发覆盖本机全部 IPv4
// 与主机名的服务端证书（server.crt / server.key）；此后台「系统设置」可
// 切换为自定义证书（custom.crt / custom.key，粘贴 PEM 保存即热生效——
// 加载器按文件 mtime 缓存，切换无需重启）。
//
// 密钥文件 0600、证书 0644；CA 10 年、服务端证书 10 年，到期前 30 天
// 自动换发；本机地址变化（加网卡 / 换 IP）导致 SAN 不覆盖时同样换发。
package tlscert

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// 证书源取值（KV system.tls_source，决定加载器用哪套文件）。
const (
	SourceSelf   = `self`   // 自建 CA 签发（默认）
	SourceCustom = `custom` // 后台粘贴的自定义证书
)

// 目录内固定文件名。
const (
	caCertFile     = `ca.crt`
	caKeyFile      = `ca.key`
	serverCertFile = `server.crt`
	serverKeyFile  = `server.key`
	customCertFile = `custom.crt`
	customKeyFile  = `custom.key`
)

// 有效期与换发窗口。
const (
	caValidity     = 10 * 365 * 24 * time.Hour
	leafValidity   = 10 * 365 * 24 * time.Hour
	renewBefore    = 30 * 24 * time.Hour // 剩余有效期低于该值即换发
	rsaKeyBits     = 2048
	snRandBits     = 128
	orgName        = `GoPanel`
	selfCommonName = `GoPanel Panel`
)

// CAPath 自建 CA 证书路径（导入浏览器 / 系统信任后自签证书不再告警）。
func CAPath(dir string) string { return filepath.Join(dir, caCertFile) }

// SelfCertPath / CustomCertPath 两套证书的证书文件路径。
func SelfCertPath(dir string) string   { return filepath.Join(dir, serverCertFile) }
func CustomCertPath(dir string) string { return filepath.Join(dir, customCertFile) }

// EnsureSelfSigned 确保自建 CA 与服务端证书可用：缺失 / 快到期 / SAN 不覆盖
// 当前地址时生成或换发（CA 合法则保留，只换叶子证书）。目录自动创建。
func EnsureSelfSigned(dir string) error {
	if err := os.MkdirAll(dir, 0o750); err != nil { // 证书目录 0750，密钥文件本身 0600
		return err
	}
	ca, caKey, err := ensureCA(dir)
	if err != nil {
		return err
	}
	sans := sanEntries()
	leaf, leafErr := loadPair(SelfCertPath(dir), selfKeyPath(dir))
	if leafErr != nil || leafNeedsIssue(leaf, sans.ips, sans.dns) {
		return issueLeaf(dir, ca, caKey, sans)
	}
	return nil
}

// sanEntries 服务端证书要覆盖的名字：本机全部 IPv4（含回环）+ 主机名。
func sanEntries() (out sanSet) {
	for _, host := range hostIPs() {
		if ip := net.ParseIP(host); ip != nil {
			out.ips = append(out.ips, ip)
		}
	}
	if hn, err := os.Hostname(); err == nil && strings.Compare(strings.TrimSpace(hn), ``) != 0 {
		out.dns = []string{hn}
	}
	return out
}

// sanSet 名字集合（签发与换发判定共用）。
type sanSet struct {
	ips []net.IP // 覆盖的 IP
	dns []string // 覆盖的主机名
}

// hostIPs 本机 IPv4 列表（与安装完成打印访问地址同一口径）。
func hostIPs() []string { return netaddrHosts() }

// ensureCA 确保自建 CA 可用：能解析、IsCA、未到换发窗口即保留；否则重建。
func ensureCA(dir string) (*x509.Certificate, crypto.Signer, error) {
	cert, signer, err := loadPairWithCert(CAPath(dir), caKeyPath(dir))
	if err == nil && cert.IsCA && time.Now().Add(renewBefore).Before(cert.NotAfter) {
		return cert, signer, nil
	}
	key, err := rsa.GenerateKey(rand.Reader, rsaKeyBits)
	if err != nil {
		return nil, nil, err
	}
	tpl := &x509.Certificate{
		SerialNumber:          randomSN(),
		Subject:               pkix.Name{Organization: []string{orgName}, CommonName: orgName + ` Root CA`},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(caValidity),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, err
	}
	if err := writePEM(CAPath(dir), `CERTIFICATE`, der, 0o644); err != nil {
		return nil, nil, err
	}
	if err := writeKey(caKeyPath(dir), key); err != nil {
		return nil, nil, err
	}
	return parsed, key, nil
}

// issueLeaf 用 CA 签发服务端证书（覆盖 ips/dns），原子落盘。
func issueLeaf(dir string, ca *x509.Certificate, caKey crypto.Signer, sans sanSet) error {
	ips, dnsNames := sans.ips, sans.dns
	key, err := rsa.GenerateKey(rand.Reader, rsaKeyBits)
	if err != nil {
		return err
	}
	tpl := &x509.Certificate{
		SerialNumber: randomSN(),
		Subject:      pkix.Name{Organization: []string{orgName}, CommonName: selfCommonName},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(leafValidity),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  ips,
		DNSNames:     dnsNames,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, ca, &key.PublicKey, caKey)
	if err != nil {
		return err
	}
	if err := writePEM(SelfCertPath(dir), `CERTIFICATE`, der, 0o644); err != nil {
		return err
	}
	return writeKey(selfKeyPath(dir), key)
}

// leafNeedsIssue 服务端证书是否需要（重新）签发。
func leafNeedsIssue(cert *x509.Certificate, ips []net.IP, dnsNames []string) bool {
	if cert == nil {
		return true
	}
	if time.Now().Add(renewBefore).After(cert.NotAfter) {
		return true
	}
	// SAN 覆盖检查：当前每个地址都必须已在证书里（多出来的旧地址无害）
	haveIP := map[string]bool{}
	for _, ip := range cert.IPAddresses {
		haveIP[ip.String()] = true
	}
	for _, ip := range ips {
		if !haveIP[ip.String()] {
			return true
		}
	}
	haveDNS := map[string]bool{}
	for _, name := range cert.DNSNames {
		haveDNS[strings.ToLower(name)] = true
	}
	for _, name := range dnsNames {
		if !haveDNS[strings.ToLower(name)] {
			return true
		}
	}
	return false
}

// randomSN 随机序列号（正整数）。
func randomSN() *big.Int {
	sn, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), snRandBits))
	if err != nil {
		return big.NewInt(time.Now().UnixNano())
	}
	return sn
}

// writePEM / writeKey 落盘（先写临时文件再改名，避免半截文件被加载）。
func writePEM(path, blockType string, der []byte, mode os.FileMode) error {
	return atomicWrite(path, mode, pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: der}))
}

func writeKey(path string, key *rsa.PrivateKey) error {
	return atomicWrite(path, 0o600, pem.EncodeToMemory(&pem.Block{
		Type: `RSA PRIVATE KEY`, Bytes: x509.MarshalPKCS1PrivateKey(key),
	}))
}

func atomicWrite(path string, mode os.FileMode, data []byte) error {
	tmp := path + `.tmp`
	if err := os.WriteFile(tmp, data, mode); err != nil { //nolint:gosec // 权限由调用方显式给定
		return err
	}
	return os.Rename(tmp, path)
}

func selfKeyPath(dir string) string { return filepath.Join(dir, serverKeyFile) }
func caKeyPath(dir string) string   { return filepath.Join(dir, caKeyFile) }
