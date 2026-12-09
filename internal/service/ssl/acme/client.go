// client.go ACME 签发客户端：通过 DNS-01 验证向 CA 申请证书。
//
// 与「直接对接 Let's Encrypt」的区别：
//   - CA 目录地址（Directory）可配置：内置 Let's Encrypt / ZeroSSL / Google，
//     也可选 custom 填写国内云厂商或自建 ACME 网关的目录地址；
//   - 验证方式固定为 DNS-01，凭据来自面板托管的云平台 DNS 账号，
//     全程不需要 CA 回连面板，内网 / 无公网入向端口的环境同样可用；
//   - 账号密钥与订单状态由面板按目录地址分租户落盘，换 CA 不需重新注册。
package acme

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"

	"github.com/mholt/acmez/v3"
	"github.com/mholt/acmez/v3/acme"
)

// 业务错误哨兵
var (
	// ErrMissingEndpoint CA 目录地址缺失
	ErrMissingEndpoint = errors.New(`缺少 ACME 目录地址`)
	// ErrMissingCredentials 缺少 DNS 账号凭据
	ErrMissingCredentials = errors.New(`缺少 DNS 账号凭据`)
	// ErrUnsupportedDomain 不支持的类型（IP 或含通配符的 IP）
	ErrUnsupportedDomain = errors.New(`不支持的域名`)
)

const (
	// challengeWaitInterval DNS 记录写入后的等待间隔
	challengeWaitInterval = 5 * time.Second
	// challengeWaitAttempts 等待次数（5s × 6 ≈ 30s，覆盖常见 DNS 生效时间）
	challengeWaitAttempts = 6
	// httpTimeout 说明：签发全程为后台任务，超时由上下文控制
	issueTimeout = 5 * time.Minute
)

// IssueRequest 签发请求
type IssueRequest struct {
	// Domains 覆盖域名（不支持 IP，ACME 仅签发 DNS 标识）
	Domains []string
	// Directory CA 目录地址
	Directory string
	// Email ACME 账号邮箱（可选）
	Email string
	// KeyType RSA 密钥位数
	KeyType string
	// DNSAccount 云平台 DNS 账号凭据
	DNSAccount *Credentials
	// CacheDir 账号密钥缓存目录（默认 data/ssl/acme/accounts）
	CacheDir string
	// TermsAgreed 是否已同意 CA 服务条款（面板发起时默认同意）
	TermsAgreed bool
	// Progress 分阶段进度回调（可选）：每进入一个阶段回调一次，
	// 由调用方（后台任务）写入任务日志，前端据此展示「签发到了哪一步」
	Progress func(message string)
}

// report 安全地报告一次阶段进度（未提供回调时忽略）
func (req *IssueRequest) report(format string, args ...any) {
	if req == nil || req.Progress == nil {
		return
	}
	req.Progress(fmt.Sprintf(format, args...))
}

// SanitizeNameForTest 测试辅助：目录地址转安全文件名
func SanitizeNameForTest(v string) string { return sanitizeName(v) }

// IssueResult 签发结果
type IssueResult struct {
	CertPEM     string            // 证书链 PEM（leaf 证书在前）
	KeyPEM      string            // 证书私钥 PEM（PKCS#8）
	Issuer      string            // 签发者（CA 证书通用名）
	Serial      string            // 证书序列号（小写十六进制）
	NotBefore   time.Time         // 证书生效起始时间
	NotAfter    time.Time         // 证书到期时间
	Certificate *x509.Certificate // 解析后的首张（leaf）证书
}

// Client ACME 客户端
type Client struct {
	client *acmez.Client // acmez 签发客户端
	dir    string        // ACME CA 目录地址
}

// NewClient 构建指定目录地址的 ACME 客户端
func NewClient(directory string) (*Client, error) {
	directory = strings.TrimSpace(directory)
	if strings.Compare(directory, ``) == 0 {
		return nil, ErrMissingEndpoint
	}
	return &Client{
		client: &acmez.Client{
			Client: &acme.Client{
				Directory: directory,
				UserAgent: userAgent(),
				// 经 httpx 走面板「代理地址」设置（海外 CA 常需代理）；
				// 不设整体超时，签发各阶段的超时由 ctx 统一控制
				HTTPClient: httpx.Client(0),
			},
		},
		dir: directory,
	}, nil
}

// Issue 走 DNS-01 完成签发（每进入一个阶段通过 req.Progress 汇报一次进度）
func (c *Client) Issue(ctx context.Context, req *IssueRequest) (*IssueResult, error) {
	if err := validateRequest(req); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, issueTimeout)
	defer cancel()

	req.report(`使用 CA 目录地址：%s`, c.dir)
	account, err := c.loadOrRegisterAccount(ctx, req)
	if err != nil {
		return nil, err
	}

	req.report(`生成证书私钥（RSA %s）`, keyTypeLabel(req.KeyType))
	signer, err := newPrivateKey(req.KeyType)
	if err != nil {
		return nil, err
	}

	req.report(`准备 DNS-01 验证所需云平台 DNS 账号`)
	solver, err := newDNSSolver(req.DNSAccount, req.Progress)
	if err != nil {
		return nil, err
	}

	sans := normalizeSans(req.Domains)
	identifiers := make([]acme.Identifier, 0, len(sans))
	for _, san := range sans {
		identifiers = append(identifiers, acme.Identifier{Type: `dns`, Value: san})
	}
	req.report(`向 CA 提交签发申请：%s`, strings.Join(sans, `, `))

	c.client.ChallengeSolvers = map[string]acmez.Solver{
		acme.ChallengeTypeDNS01: solver,
	}
	certs, err := c.client.ObtainCertificate(ctx, acmez.OrderParameters{
		Account:     account,
		Identifiers: identifiers,
		CSR:         csrSource{sans: sans, key: signer},
	})
	if err != nil {
		return nil, translateACMAError(err)
	}
	if len(certs) == 0 {
		return nil, fmt.Errorf(`CA 未返回证书`)
	}
	req.report(`CA 已签发证书，正在解析证书链`)

	chainPEM := buildChainPEM(certs)
	leaf, err := parseLeaf(chainPEM)
	if err != nil {
		return nil, err
	}
	keyPEM, err := encodeECKey(signer)
	if err != nil {
		return nil, err
	}
	req.report(`证书解析完成：签发者 %s，有效期至 %s`,
		leaf.Issuer.CommonName, leaf.NotAfter.Format(`2006-01-02`))
	return &IssueResult{
		CertPEM:     chainPEM,
		KeyPEM:      keyPEM,
		Issuer:      leaf.Issuer.CommonName,
		Serial:      strings.ToLower(leaf.SerialNumber.Text(16)),
		NotBefore:   leaf.NotBefore,
		NotAfter:    leaf.NotAfter,
		Certificate: leaf,
	}, nil
}

// keyTypeLabel 密钥位数展示（空值按默认 2048 处理）
func keyTypeLabel(keyType string) string {
	if strings.Compare(strings.TrimSpace(keyType), ``) == 0 {
		return `2048`
	}
	return strings.TrimSpace(keyType)
}

// loadOrRegisterAccount 读取本地账号密钥，缺失时向 CA 注册新账号
func (c *Client) loadOrRegisterAccount(ctx context.Context, req *IssueRequest) (acme.Account, error) {
	dir := req.CacheDir
	if strings.Compare(dir, ``) == 0 {
		dir = accountDir
	}
	path := accountKeyPath(dir, req.Directory)
	key, err := loadAccountKey(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return acme.Account{}, err
		}
		key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return acme.Account{}, fmt.Errorf(`生成 ACME 账号密钥失败: %w`, err)
		}
		if err := saveAccountKey(path, key); err != nil {
			return acme.Account{}, err
		}
	}

	account := acme.Account{PrivateKey: key}
	if strings.Compare(req.Email, ``) != 0 {
		account.Contact = []string{`mailto:` + strings.TrimSpace(req.Email)}
	}
	account.TermsOfServiceAgreed = true

	// 已注册账号直接复用，避免重复建号触发 CA 速率限制
	if existing, err := c.client.GetAccount(ctx, account); err == nil {
		return existing, nil
	}
	registered, err := c.client.NewAccount(ctx, account)
	if err != nil {
		return acme.Account{}, translateACMAError(err)
	}
	return registered, nil
}

// validateRequest 校验签发入参
func validateRequest(req *IssueRequest) error {
	if req == nil {
		return ErrMissingEndpoint
	}
	if strings.Compare(strings.TrimSpace(req.Directory), ``) == 0 {
		return ErrMissingEndpoint
	}
	if len(req.Domains) == 0 {
		return fmt.Errorf(`%w: 至少需要一个域名`, ErrUnsupportedDomain)
	}
	if req.DNSAccount == nil {
		return ErrMissingCredentials
	}
	return nil
}

// normalizeSans 归一化 SAN：去重、去通配符前缀（ACME 标识不含 *）
func normalizeSans(domains []string) []string {
	seen := make(map[string]bool, len(domains))
	out := make([]string, 0, len(domains))
	for _, domain := range domains {
		d := strings.ToLower(strings.TrimSpace(domain))
		d = strings.TrimPrefix(d, `*.`)
		if strings.Compare(d, ``) == 0 || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	return out
}

// ACMECAFromModel 由证书模型解析 CA 目录地址（自定义地址优先）
func ACMECAFromModel(m *certificatedata.Certificate) (string, error) {
	if m == nil {
		return ``, ErrMissingEndpoint
	}
	if endpoint := strings.TrimSpace(m.CAEndpoint); strings.Compare(endpoint, ``) != 0 {
		return endpoint, nil
	}
	if endpoint := certificatedata.CAEndpoint(m.CA); strings.Compare(endpoint, ``) != 0 {
		return endpoint, nil
	}
	return ``, fmt.Errorf(`%w: 请为证书选择 CA 或填写 ACME 目录地址`, ErrMissingEndpoint)
}
