// account.go ACME 账号密钥的本地存储：按 CA 目录地址分租户落盘。
//
// 账号密钥泄露等价于账号被接管，因此文件权限固定为 0600、目录 0700。
// 从 client.go 抽离以控制单文件行数。
package acme

import (
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// accountDir ACME 账号密钥目录
const accountDir = `data/ssl/acme/accounts`

// accountKeyPath 账号密钥路径（按目录地址隔离，支持多 CA 并存）
func accountKeyPath(dir, directory string) string {
	return filepath.Join(dir, sanitizeName(directory)+`.key`)
}

// sanitizeName 把目录地址转为安全的文件名
func sanitizeName(v string) string {
	replacer := strings.NewReplacer(
		`https://`, ``, `http://`, ``, `:`, `_`, `/`, `_`, `?`, `_`, `&`, `_`, `=`, `_`, `.`, `-`)
	name := replacer.Replace(strings.ToLower(strings.TrimSpace(v)))
	name = strings.Trim(name, `_-`)
	if strings.Compare(name, ``) == 0 {
		name = `default`
	}
	if len(name) > 80 {
		name = name[:80]
	}
	return name
}

// loadAccountKey 读取 ECDSA 账号密钥
func loadAccountKey(path string) (*ecdsa.PrivateKey, error) {
	// #nosec G304 -- 路径为 ACME 账户密钥文件（证书存储目录内固定文件名）
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, fmt.Errorf(`ACME 账号密钥格式错误: %s`, path)
	}
	if key, err := x509.ParseECPrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf(`解析 ACME 账号密钥失败: %w`, err)
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf(`ACME 账号密钥类型不支持`)
	}
	return key, nil
}

// saveAccountKey 落盘账号密钥（0600，账号密钥泄露等价于账号被接管）
func saveAccountKey(path string, key *ecdsa.PrivateKey) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	pemData := pem.EncodeToMemory(&pem.Block{Type: `EC PRIVATE KEY`, Bytes: der})
	tmp := path + `.tmp`
	if err := os.WriteFile(tmp, pemData, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
