// key.go 签发相关密钥与 PEM 编解码。
//
// 说明：证书私钥统一使用 ECDSA P-256（体积小、握手快），
// 与面板私有 CA 的 RSA 体系互不影响；KeyType 字段仅为兼容已有表单，
// 传入 rsa 相关取值时回退 ECDSA（ACME 对密钥类型无强制要求）。
package acme

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"strings"

	"github.com/mholt/acmez/v3"
	"github.com/mholt/acmez/v3/acme"
)

// newPrivateKey 生成证书私钥
func newPrivateKey(_ string) (crypto.Signer, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf(`生成证书私钥失败: %w`, err)
	}
	return key, nil
}

// encodeECKey 输出 PKCS#8 私钥 PEM
func encodeECKey(signer crypto.Signer) (string, error) {
	der, err := x509.MarshalPKCS8PrivateKey(signer)
	if err != nil {
		return ``, fmt.Errorf(`序列化证书私钥失败: %w`, err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: `PRIVATE KEY`, Bytes: der})), nil
}

// csrSource 按需生成 CSR（acmez 会在订单进入 finalize 阶段时调用）
type csrSource struct {
	sans []string      // 证书 SAN 域名列表（已去通配符前缀）
	key  crypto.Signer // 证书私钥
}

// CSR 生成并缓存 CSR
func (s csrSource) CSR(_ context.Context, _ []acme.Identifier) (*x509.CertificateRequest, error) {
	return acmez.NewCSR(s.key, s.sans)
}

// buildChainPEM 拼接证书链 PEM（acmez 返回顺序即 leaf 优先）
func buildChainPEM(certs []acme.Certificate) string {
	var builder strings.Builder
	for _, cert := range certs {
		builder.Write(cert.ChainPEM)
	}
	return builder.String()
}

// parseLeaf 解析证书链中的首张证书
func parseLeaf(chainPEM string) (*x509.Certificate, error) {
	rest := []byte(chainPEM)
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			return nil, fmt.Errorf(`证书链中不含有效证书`)
		}
		if strings.Compare(block.Type, `CERTIFICATE`) != 0 {
			continue
		}
		return x509.ParseCertificate(block.Bytes)
	}
}
