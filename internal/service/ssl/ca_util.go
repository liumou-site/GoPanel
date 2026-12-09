// ca_util.go 证书解析与序列号等纯函数工具。
package ssl

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"strings"
)

// ParseKeyType 解析密钥位数（非法值回退 2048；最大 4096 防止误输入导致长时间阻塞）
func ParseKeyType(v string) int {
	switch strings.TrimSpace(v) {
	case `4096`:
		return 4096
	case `3072`:
		return 3072
	default:
		return 2048
	}
}

// randomSerial 生成随机序列号（128 位正数）
func randomSerial() (*big.Int, error) {
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return nil, fmt.Errorf(`生成证书序列号失败: %w`, err)
	}
	return serial, nil
}

// serialFromHex 由十六进制序列号还原（用于按原序列号重签，保证续期后指纹可追溯）
func serialFromHex(hex string) *big.Int {
	hex = strings.TrimSpace(hex)
	if strings.Compare(hex, ``) == 0 {
		return nil
	}
	serial := new(big.Int)
	if _, ok := serial.SetString(hex, 16); !ok {
		return nil
	}
	return serial
}

// parseCertificate 解析首个 PEM 证书块
func parseCertificate(certPEM []byte) (*x509.Certificate, error) {
	var lastErr error
	rest := certPEM
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		if strings.Compare(block.Type, `CERTIFICATE`) != 0 {
			continue
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			lastErr = err
			continue
		}
		return cert, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf(`PEM 中不含有效证书`)
}

// parsePrivateKey 解析 PKCS#1 / PKCS#8 私钥
func parsePrivateKey(keyPEM []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(keyPEM)
	if block == nil {
		return nil, fmt.Errorf(`PEM 中不含有效私钥`)
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf(`解析私钥失败: %w`, err)
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf(`仅支持 RSA 私钥`)
	}
	return key, nil
}

// writeFile 原子写文件（先写临时文件再重命名，避免半截文件）
func writeFile(path string, data []byte, mode os.FileMode) error {
	tmp := path + `.tmp`
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
