// helper.go 云厂商证书服务的公共小工具：订单轮询节奏、证书解析与错误判定。
//
// 抽出来的原因：四家厂商的「提交订单 → 等签发 → 取回证书」流程形状一致，
// 差异只在 SDK 调用与状态字段；把轮询与解析收敛在这里，各适配器只写自己的接口。
package certprovider

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"time"
)

// 订单轮询节奏：5 秒一次、最多 60 次（约 5 分钟）
const (
	orderWaitInterval = 5 * time.Second
	orderWaitAttempts = 60
)

// pollFn 查询一次订单：返回结果（已签发时非 nil）与状态描述（进日志用）
type pollFn func() (*IssueResult, string, error)

// waitOrder 按固定节奏轮询订单，命中结果即返回。
//
// 厂商侧签发通常几秒到几分钟；面板不无限等，超时由调用方给出「稍后重试」提示 ——
// 证书订单在厂商侧仍然有效，重试不会重复计费。
func waitOrder(ctx context.Context, req *IssueRequest, orderID string, poll pollFn) error {
	for attempt := 1; attempt <= orderWaitAttempts; attempt++ {
		result, status, err := poll()
		if err != nil {
			return err
		}
		if result != nil {
			req.report(`厂商已签发证书，正在写入证书与私钥`)
			return nil
		}
		if attempt == 1 || attempt%6 == 0 {
			req.report(`等待厂商签发（第 %d 次查询，状态：%s）`, attempt, status)
		}
		if err := waitStep(ctx, orderWaitInterval); err != nil {
			return err
		}
	}
	return fmt.Errorf(`等待厂商签发超时（订单 %s），请在厂商控制台确认状态后在证书中心重新签发`,
		orderID)
}

// waitStep 等待一个轮询间隔（可被上下文取消）
func waitStep(ctx context.Context, interval time.Duration) error {
	timer := time.NewTimer(interval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// parseResult 解析厂商回传的证书与私钥，补出签发者、序列号与到期时间
func parseResult(certPEM, keyPEM string) (*IssueResult, error) {
	certPEM = strings.TrimSpace(certPEM)
	keyPEM = strings.TrimSpace(keyPEM)
	if strings.Compare(certPEM, ``) == 0 {
		return nil, fmt.Errorf(`厂商未返回证书内容`)
	}
	if strings.Compare(keyPEM, ``) == 0 {
		return nil, fmt.Errorf(`厂商未返回证书私钥（该订单可能要求自行提交 CSR）`)
	}
	leaf, err := firstCertificate(certPEM)
	if err != nil {
		return nil, err
	}
	return &IssueResult{
		CertPEM:  certPEM + "\n",
		KeyPEM:   keyPEM + "\n",
		Issuer:   leaf.Issuer.CommonName,
		Serial:   strings.ToLower(leaf.SerialNumber.Text(16)),
		NotAfter: leaf.NotAfter.Unix(),
	}, nil
}

// firstCertificate 取证书链首张（leaf）证书
func firstCertificate(chainPEM string) (*x509.Certificate, error) {
	rest := []byte(chainPEM)
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			return nil, fmt.Errorf(`厂商返回的证书链不含有效证书`)
		}
		if strings.Compare(block.Type, `CERTIFICATE`) != 0 {
			continue
		}
		return x509.ParseCertificate(block.Bytes)
	}
}

// errorsAs 对 errors.As 的薄封装（各厂商 SDK 错误类型不同，统一转译入口用）
func errorsAs(err error, target any) bool { return errors.As(err, target) }

// parseSignedResult 解析厂商已签发但私钥可能另字段返回的结果
// （华为云把证书与私钥分成两个接口字段返回，需单独拼装）
func parseSignedResult(certPEM, keyPEM, status string) (*IssueResult, string, error) {
	result, err := parseResult(certPEM, keyPEM)
	if err != nil {
		return nil, status, err
	}
	return result, status, nil
}
