// MySQL TLS 配置构造与全局注册名指纹（自 client.go 拆分，保持行数与参数规范）。
package database

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"strings"
)

// tlsParams 一组 MySQL TLS 证书配置。
type tlsParams struct {
	rootCert   string
	clientCert string
	clientKey  string
	skipVerify bool
	serverName string
}

// tlsConfigKey 返回 TLS 配置内容指纹，用于 MySQL 驱动全局注册名去重。
func tlsConfigKey(p tlsParams) string {
	rootCert, clientCert, clientKey, skipVerify, serverName := p.rootCert, p.clientCert, p.clientKey, p.skipVerify, p.serverName
	sum := sha256.Sum256([]byte(fmt.Sprintf(`%t\x00%s\x00%s\x00%s\x00%s`, skipVerify, rootCert, clientCert, clientKey, serverName)))
	return fmt.Sprintf(`%x`, sum[:8])
}

// buildTLS 从 PEM 构造 TLS 配置；serverName 为空时不启用主机名校验（unix socket）。
func buildTLS(p tlsParams) (*tls.Config, error) {
	rootCert, clientCert, clientKey, skipVerify, serverName := p.rootCert, p.clientCert, p.clientKey, p.skipVerify, p.serverName
	cfg := &tls.Config{
		// #nosec G402 -- 面板显式开关，默认为 false 校验证书
		InsecureSkipVerify: skipVerify,
		MinVersion:         tls.VersionTLS12,
		ServerName:         serverName,
	}
	if strings.Compare(rootCert, ``) != 0 {
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM([]byte(rootCert)) {
			return nil, fmt.Errorf(`CA 证书解析失败`)
		}
		cfg.RootCAs = pool
	}
	if strings.Compare(clientCert, ``) != 0 && strings.Compare(clientKey, ``) != 0 {
		cert, err := tls.X509KeyPair([]byte(clientCert), []byte(clientKey))
		if err != nil {
			return nil, fmt.Errorf(`客户端证书解析失败: %w`, err)
		}
		cfg.Certificates = []tls.Certificate{cert}
	}
	return cfg, nil
}
