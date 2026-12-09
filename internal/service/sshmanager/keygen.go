// keygen.go SSH 密钥对生成（OpenSSH 兼容格式 PEM，不落盘）。
package sshmanager

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/pem"
	"fmt"
	"strings"

	sshdata "cnb.cool/liumou178/GoPanel/internal/model/ssh"

	"golang.org/x/crypto/ssh"
)

// GenerateKeyPair 生成密钥对（私钥为 OpenSSH 格式 PEM，可直接保存使用）。
// passphrase 非空时私钥以 OpenSSH 加密格式（bcrypt KDF）输出。
func GenerateKeyPair(kind sshdata.KeyType, bits int, comment, passphrase string) (*sshdata.GeneratedKey, error) {
	if !kind.Valid() {
		return nil, fmt.Errorf(`%w: 不支持的密钥类型 %s`, ErrInvalidInput, kind)
	}
	if bits <= 0 {
		switch kind {
		case sshdata.KeyTypeRSA:
			bits = 4096
		case sshdata.KeyTypeECDSA:
			bits = 256
		default:
			bits = 256
		}
	}
	var privateKey interface{}
	var err error
	switch kind {
	case sshdata.KeyTypeEd25519:
		_, priv, genErr := ed25519.GenerateKey(rand.Reader)
		privateKey, err = priv, genErr
		bits = 256
	case sshdata.KeyTypeRSA:
		if bits < 2048 || bits > 8192 {
			return nil, fmt.Errorf(`%w: RSA 密钥长度需在 2048~8192 之间`, ErrInvalidInput)
		}
		privateKey, err = rsa.GenerateKey(rand.Reader, bits)
	case sshdata.KeyTypeECDSA:
		switch bits {
		case 0, 256:
			bits = 256
			privateKey, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		case 384:
			privateKey, err = ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
		case 521:
			privateKey, err = ecdsa.GenerateKey(elliptic.P521(), rand.Reader)
		default:
			return nil, fmt.Errorf(`%w: ECDSA 密钥长度仅支持 256/384/521`, ErrInvalidInput)
		}
	}
	if err != nil {
		return nil, fmt.Errorf(`生成密钥失败: %w`, err)
	}
	var privatePEM string
	if strings.Compare(passphrase, ``) != 0 {
		// 口令加密必须用 OpenSSH 专有格式（bcrypt KDF）：
		// OpenSSH 客户端不识别加密的 PKCS#8 / PKCS#1 PEM
		block, mErr := ssh.MarshalPrivateKeyWithPassphrase(privateKey, comment, []byte(passphrase))
		if mErr != nil {
			return nil, fmt.Errorf(`加密编码私钥失败: %w`, mErr)
		}
		privatePEM = string(pem.EncodeToMemory(block))
	} else {
		// 未加密私钥同样输出 OpenSSH 专有格式：ed25519 的 PKCS#8 虽然能被
		// Go 解析，但 OpenSSH 客户端会报 "invalid format"，导致私钥无法用于
		// 公钥认证。统一使用 ssh.MarshalPrivateKey（BEGIN OPENSSH PRIVATE KEY）。
		block, mErr := ssh.MarshalPrivateKey(privateKey, comment)
		if mErr != nil {
			return nil, fmt.Errorf(`编码私钥失败: %w`, mErr)
		}
		privatePEM = string(pem.EncodeToMemory(block))
	}
	sshPub, err := ssh.NewPublicKey(publicOf(privateKey))
	if err != nil {
		return nil, fmt.Errorf(`导出公钥失败: %w`, err)
	}
	pubText := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub)))
	if strings.Compare(comment, ``) != 0 {
		pubText += ` ` + comment
	}
	return &sshdata.GeneratedKey{
		Type:        kind,
		Bits:        bits,
		PrivateKey:  privatePEM,
		PublicKey:   pubText,
		Fingerprint: ssh.FingerprintSHA256(sshPub),
		Comment:     comment,
	}, nil
}

// publicOf 提取私钥对应的公钥
func publicOf(privateKey interface{}) interface{} {
	switch k := privateKey.(type) {
	case ed25519.PrivateKey:
		return k.Public()
	case *ed25519.PrivateKey:
		if k == nil {
			return nil
		}
		return k.Public()
	case *rsa.PrivateKey:
		if k == nil {
			return nil
		}
		return &k.PublicKey
	case *ecdsa.PrivateKey:
		if k == nil {
			return nil
		}
		return &k.PublicKey
	}
	return privateKey
}
