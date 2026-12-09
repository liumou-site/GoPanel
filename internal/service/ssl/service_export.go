// service_export.go 证书导出：按格式输出证书与私钥材料。
//
// pem=证书链+私钥合并（默认，可再导入面板或供 Nginx 使用）；
// zip=cert.pem + key.pem 分离文件压缩包；
// pfx=PKCS#12（Windows/IIS 导入），必须设置打开密码。
package ssl

import (
	"archive/zip"
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"strings"

	pkcs12 "software.sslmate.com/src/go-pkcs12"
)

// 导出格式取值（/certificate/:id/export 的 format 参数）
const (
	// ExportPEM 合并 PEM（证书链在前、私钥在后）
	ExportPEM = `pem`
	// ExportZIP 分离文件压缩包（cert.pem / key.pem）
	ExportZIP = `zip`
	// ExportPFX PKCS#12（含证书链与私钥，密码保护）
	ExportPFX = `pfx`
)

// ValidExportFormat 校验导出格式取值
func ValidExportFormat(v string) bool {
	switch v {
	case ExportPEM, ExportZIP, ExportPFX:
		return true
	}
	return false
}

// Export 按格式导出证书，返回文件字节与扩展名（MIME 类型由 handler 定）。
// 缺少可用私钥（手工导入未提供 / 云平台证书未落私钥）返回 ErrInvalidInput，
// 由 handler 映射为 400 并透传具体原因。
func (s *Service) Export(uuid, format, password string) ([]byte, string, error) {
	if !ValidExportFormat(format) {
		return nil, ``, fmt.Errorf(`%w: 不支持的导出格式 %s`, ErrInvalidInput, format)
	}
	certPEM, keyPEM, err := s.KeyPair(uuid)
	if err != nil {
		return nil, ``, err
	}
	switch format {
	case ExportPEM:
		var b strings.Builder
		b.WriteString(strings.TrimRight(certPEM, "\n"))
		b.WriteString("\n")
		b.WriteString(keyPEM)
		return []byte(b.String()), `pem`, nil
	case ExportZIP:
		return zipBundle(certPEM, keyPEM)
	default: // ExportPFX
		return pfxBundle(certPEM, keyPEM, password)
	}
}

// zipEntry 压缩包内文件（有序，避免 map 遍历乱序）
type zipEntry struct {
	name    string
	content string
}

// zipBundle 打包分离的证书与私钥文件
func zipBundle(certPEM, keyPEM string) ([]byte, string, error) {
	entries := []zipEntry{
		{name: `cert.pem`, content: strings.TrimRight(certPEM, "\n") + "\n"},
		{name: `key.pem`, content: keyPEM},
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, entry := range entries {
		f, err := zw.Create(entry.name)
		if err != nil {
			return nil, ``, err
		}
		if _, err := f.Write([]byte(entry.content)); err != nil {
			return nil, ``, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, ``, err
	}
	return buf.Bytes(), `zip`, nil
}

// pfxBundle 编码 PKCS#12（证书链 + 私钥，密码保护）
func pfxBundle(certPEM, keyPEM, password string) ([]byte, string, error) {
	if strings.Compare(strings.TrimSpace(password), ``) == 0 {
		return nil, ``, fmt.Errorf(`%w: 导出 PFX 需要设置打开密码`, ErrInvalidInput)
	}
	leaf, chain, err := parseCertChain(certPEM)
	if err != nil {
		return nil, ``, err
	}
	key, err := parsePrivateKeyPEM(keyPEM)
	if err != nil {
		return nil, ``, err
	}
	data, err := pkcs12.LegacyRC2.WithRand(rand.Reader).Encode(key, leaf, chain, password)
	if err != nil {
		return nil, ``, err
	}
	return data, `pfx`, nil
}

// parseCertChain 解析 PEM 证书链：首个为叶子证书，其余为上级链
func parseCertChain(certPEM string) (*x509.Certificate, []*x509.Certificate, error) {
	rest := []byte(certPEM)
	var leaf *x509.Certificate
	chain := []*x509.Certificate{}
	for {
		block, restNext := pem.Decode(rest)
		if block == nil {
			break
		}
		rest = restNext
		if strings.Compare(block.Type, `CERTIFICATE`) != 0 {
			continue
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, nil, fmt.Errorf(`%w: 证书解析失败: %v`, ErrInvalidInput, err)
		}
		if leaf == nil {
			leaf = cert
			continue
		}
		chain = append(chain, cert)
	}
	if leaf == nil {
		return nil, nil, fmt.Errorf(`%w: 证书内容为空`, ErrInvalidInput)
	}
	return leaf, chain, nil
}

// parsePrivateKeyPEM 解析 PEM 私钥（PKCS8 / PKCS1 / SEC1 EC）
func parsePrivateKeyPEM(keyPEM string) (crypto.PrivateKey, error) {
	block, _ := pem.Decode([]byte(keyPEM))
	if block == nil {
		return nil, fmt.Errorf(`%w: 私钥内容为空`, ErrInvalidInput)
	}
	if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	if key, err := x509.ParseECPrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	return nil, fmt.Errorf(`%w: 私钥格式不支持`, ErrInvalidInput)
}
