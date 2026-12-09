// test.go DNS 账号「测试连接」。
//
// 两种场景：
//  1. 配置页测试未保存的凭据（表单里新填的 AK/SK 或 Token）；
//  2. 测试已保存账号（凭据字段留空沿用原值；新填字段优先，便于改密后先测再存）。
//
// 连通性校验由 acme 适配层注入（RegisterCredentialVerifier），
// 本包不反向依赖 acme 以避免包循环。
package dnsaccount

import (
	"context"
	"fmt"
	"strings"
	"time"

	dnsaccountdata "cnb.cool/liumou178/GoPanel/internal/model/dnsaccount"

	"cnb.cool/liumou178/GoPanel/internal/secret"
)

// credentialVerifier 凭据连通性校验实现（应用启动时由 acme 适配层注入一次）
var credentialVerifier func(ctx context.Context, cred *Credentials) error

// RegisterCredentialVerifier 注入凭据校验实现（应用启动时调用一次）
func RegisterCredentialVerifier(fn func(ctx context.Context, cred *Credentials) error) {
	credentialVerifier = fn
}

// TestInput 测试连接入参（凭据字段留空表示沿用已保存的值）
type TestInput struct {
	Uuid         string `json:"uuid"`          // 待测试账号 UUID（可选；为空时测试表单凭据）
	Provider     string `json:"provider"`      // DNS 厂商标识（Uuid 为空时必填）
	AccessKey    string `json:"access_key"`    // 访问密钥 ID（留空沿用原值）
	AccessSecret string `json:"access_secret"` // 访问密钥 Secret（留空沿用原值）
	APIToken     string `json:"api_token"`     // API Token（留空沿用原值）
	Region       string `json:"region"`        // 地域（留空沿用原值）
}

// TestResult 测试连接结果
type TestResult struct {
	OK        bool   `json:"ok"`         // 是否连通
	Message   string `json:"message"`    // 结果描述（失败时为厂商错误摘要）
	LatencyMs int64  `json:"latency_ms"` // 探测耗时（毫秒）
	Provider  string `json:"provider"`   // 实际使用的厂商标识
}

// Test 校验 DNS 账号凭据连通性。
//
// 结果始终经 200 响应返回（OK=false 表示凭据或网络问题），仅入参不合法
// 或账号不存在时返回错误。
func (s *Service) Test(ctx context.Context, in *TestInput) (*TestResult, error) {
	cred, err := s.resolveTestCredentials(in)
	if err != nil {
		return nil, err
	}
	if credentialVerifier == nil {
		return nil, fmt.Errorf(`测试连接功能未装配，请重启面板后重试`)
	}
	start := time.Now()
	verifyErr := credentialVerifier(ctx, cred)
	result := &TestResult{
		Message:   `连接成功`,
		LatencyMs: time.Since(start).Milliseconds(),
		Provider:  cred.Provider,
	}
	if verifyErr != nil {
		result.Message = verifyErr.Error()
		return result, nil
	}
	result.OK = true
	return result, nil
}

// resolveTestCredentials 归并出待测试凭据：已保存凭据为底、表单新填字段覆盖。
func (s *Service) resolveTestCredentials(in *TestInput) (*Credentials, error) {
	var (
		provider, accessKey, region string
		accessSecret, apiToken      string
	)
	if strings.Compare(in.Uuid, ``) != 0 {
		m, err := s.load(in.Uuid)
		if err != nil {
			return nil, err
		}
		provider = m.Provider
		accessKey = m.AccessKey
		region = m.Region
		var err2 error
		if accessSecret, err2 = secret.Decrypt(m.AccessSecret, secret.ContextDNSAccountCredential); err2 != nil {
			return nil, err2
		}
		if apiToken, err2 = secret.Decrypt(m.APIToken, secret.ContextDNSAccountCredential); err2 != nil {
			return nil, err2
		}
	}
	if p := strings.ToLower(strings.TrimSpace(in.Provider)); strings.Compare(p, ``) != 0 {
		provider = p
	}
	if strings.Compare(in.AccessKey, ``) != 0 {
		accessKey = strings.TrimSpace(in.AccessKey)
	}
	if strings.Compare(in.AccessSecret, ``) != 0 {
		accessSecret = strings.TrimSpace(in.AccessSecret)
	}
	if strings.Compare(in.APIToken, ``) != 0 {
		apiToken = strings.TrimSpace(in.APIToken)
	}
	if strings.Compare(in.Region, ``) != 0 {
		region = strings.TrimSpace(in.Region)
	}
	if !dnsaccountdata.ValidProvider(provider) {
		return nil, ErrInvalidInput
	}
	cred := &Credentials{
		Provider:     provider,
		AccessKey:    accessKey,
		AccessSecret: accessSecret,
		APIToken:     apiToken,
		Region:       region,
	}
	if err := ensureCredential(&Input{
		Provider:     cred.Provider,
		AccessKey:    cred.AccessKey,
		AccessSecret: cred.AccessSecret,
		APIToken:     cred.APIToken,
	}, nil); err != nil {
		return nil, err
	}
	return cred, nil
}
