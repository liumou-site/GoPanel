// acme_issue.go 云平台（ACME 协议）证书的签发与续期。
//
// 与私有 CA 签发（ca.go）的区别：
//   - 证书由外部 CA 签发，私钥仍由面板生成并托管（0600 落盘）；
//   - 需指定「CA 目录地址 + 云平台 DNS 账号」，通过 DNS-01 完成域名所有权验证；
//   - 续期不改变证书实体与站点引用关系，续期一次全部引用站点生效。
package ssl

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	certificatedata "cnb.cool/liumou.site/GoPanel/internal/model/certificate"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"

	"cnb.cool/liumou.site/GoPanel/internal/service/ssl/acme"

	"go.uber.org/zap"
)

// dnsAccountResolver DNS 账号凭据解析（由 service 包注入，避免包循环依赖）
var dnsAccountResolver func(uuid string) (*acme.Credentials, error)

// RegisterDNSAccountResolver 注入 DNS 账号凭据解析实现（应用启动时调用一次）
func RegisterDNSAccountResolver(fn func(uuid string) (*acme.Credentials, error)) {
	dnsAccountResolver = fn
}

// resolveDNSAccount 解析 DNS 账号凭据
func resolveDNSAccount(uuid string) (*acme.Credentials, error) {
	if dnsAccountResolver == nil {
		return nil, ErrDNSAccountRequired
	}
	return dnsAccountResolver(uuid)
}

// ACMEInput 云平台签发入参
type ACMEInput struct {
	Name           string   `json:"name"`             // 证书名称
	Domains        []string `json:"domains"`          // 域名列表
	CA             string   `json:"ca"`               // 使用的 CA 标识
	CAEndpoint     string   `json:"ca_endpoint"`      // CA API 端点
	DNSAccountUuid string   `json:"dns_account_uuid"` // DNS 解析账号 UUID
	Email          string   `json:"acme_email"`       // ACME 注册邮箱
	KeyType        string   `json:"key_type"`         // 密钥类型
	AutoRenew      string   `json:"auto_renew"`       // 自动续签开关
	Remark         string   `json:"remark"`           // 备注
}

// 业务错误哨兵
var (
	// ErrDNSAccountRequired 未选择云平台 DNS 账号
	ErrDNSAccountRequired = errors.New(`请选择用于 DNS-01 验证的云平台 DNS 账号`)
	// ErrInvalidDomainsForACME ACME 不支持的域名（IP 等）
	ErrInvalidDomainsForACME = errors.New(`云平台签发仅支持域名，不支持 IP 地址`)
)

// acmeIssuer 签发器工厂（测试可替换为桩实现）
var acmeIssuer = func(directory string) (acmeIssuerClient, error) {
	client, err := acme.NewClient(directory)
	if err != nil {
		return nil, err
	}
	return client, nil
}

// acmeIssuerClient ACME 客户端能力集（便于测试替换）
type acmeIssuerClient interface {
	Issue(ctx context.Context, req *acme.IssueRequest) (*acme.IssueResult, error)
}

// IssueACME 通过云平台（ACME 协议）签发证书（同步实现）。
//
// 流程：校验入参 → 解析 CA 目录地址 → 解密 DNS 账号凭据 → DNS-01 签发 → 落库落盘。
//
// 注意：DNS-01 需要等待 DNS 生效，整条链路可达数分钟。**HTTP 入口不使用本方法**，
// 而是走 IssueACMETask 创建后台任务（见 acme_task.go），避免前端请求超时打断；
// 本方法保留给任务步骤与测试复用。
func (s *Service) IssueACME(ctx context.Context, in *ACMEInput) (*certificatedata.SSLCertView, error) {
	m, err := s.prepareACMEIssue(in)
	if err != nil {
		return nil, err
	}
	env, err := s.prepareACMEEnv(m)
	if err != nil {
		return nil, err
	}
	keyPEM, err := s.obtainACME(ctx, m, env, nil)
	if err != nil {
		// 尚未落库，失败信息无处回写（证书实体不存在），仅通过错误返回给调用方
		return nil, err
	}
	if err := certificateRepo.Create(m); err != nil {
		return nil, err
	}
	// 私钥以证书 Id 命名落盘，须在拿到主键后写入（数据库不存私钥）
	setCertificateKey(m, keyPEM)
	logger.Info(`云平台签发证书成功`,
		zap.String(`uuid`, m.Uuid), zap.String(`name`, m.Name),
		zap.String(`ca`, m.CA), zap.String(`domains`, m.Domains))
	return s.Get(m.Uuid)
}

// prepareACMEIssue 校验签发入参并构造证书模型（不落库）
func (s *Service) prepareACMEIssue(in *ACMEInput) (*certificatedata.Certificate, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.CAEndpoint = strings.TrimSpace(in.CAEndpoint)
	in.Email = strings.TrimSpace(in.Email)
	if in.Name == `` || len(in.Domains) == 0 {
		return nil, ErrInvalidInput
	}
	if in.DNSAccountUuid == `` {
		return nil, ErrDNSAccountRequired
	}
	if err := rejectNonDomainInputs(in.Domains); err != nil {
		return nil, err
	}
	exists, err := certificateRepo.Count(&certificatedata.QueryRequest{Name: &in.Name})
	if err != nil {
		return nil, err
	}
	if exists > 0 {
		return nil, ErrConflict
	}

	m := &certificatedata.Certificate{
		Name:           in.Name,
		Domains:        strings.Join(in.Domains, `,`),
		Source:         certificatedata.CertSourceACME,
		CA:             in.CA,
		CAEndpoint:     in.CAEndpoint,
		DNSAccountUuid: in.DNSAccountUuid,
		ACMEEmail:      in.Email,
		KeyType:        in.KeyType,
		AutoRenew:      in.AutoRenew,
		Remark:         in.Remark,
	}
	m.ApplyDefaults()
	if !certificatedata.ValidCertSource(m.Source) || !certificatedata.ValidCA(m.CA) && m.CAEndpoint == `` {
		return nil, ErrInvalidInput
	}
	return m, nil
}

// RenewACME 续期云平台证书（沿用原实体，域名变更时同步更新；同步实现）。
//
// 同 IssueACME：HTTP 入口走 RenewACMETask，本方法保留给任务步骤、自动续签调度与测试。
func (s *Service) RenewACME(ctx context.Context, uuid string, domains []string) (*certificatedata.SSLCertView, error) {
	m, err := s.prepareACMERenew(uuid, domains)
	if err != nil {
		return nil, err
	}
	env, err := s.prepareACMEEnv(m)
	if err != nil {
		return nil, err
	}
	keyPEM, err := s.obtainACME(ctx, m, env, nil)
	if err != nil {
		return nil, err
	}
	setCertificateKey(m, keyPEM)
	if err := certificateRepo.Update(m); err != nil {
		return nil, err
	}
	s.reloadBoundSites(m)
	logger.Info(`云平台续期证书成功`,
		zap.String(`uuid`, m.Uuid), zap.String(`name`, m.Name), zap.Uint(`not_after`, m.NotAfter))
	return s.Get(m.Uuid)
}

// prepareACMERenew 校验续期入参并取出证书模型（不落库）
func (s *Service) prepareACMERenew(uuid string, domains []string) (*certificatedata.Certificate, error) {
	m, err := certificateRepo.GetBy(&certificatedata.QueryRequest{Uuid: uuid})
	if err != nil {
		return nil, ErrNotFound
	}
	if m.Source != certificatedata.CertSourceACME {
		return nil, fmt.Errorf(`%w: 仅云平台签发的证书支持该续期方式`, ErrInvalidInput)
	}
	if len(domains) > 0 {
		if err := rejectNonDomainInputs(domains); err != nil {
			return nil, err
		}
		m.Domains = certificatedata.NormalizeDomains(strings.Join(domains, `,`))
	}
	return m, nil
}

// acmeIssueEnv 一次签发的执行环境（准备阶段产物）
type acmeIssueEnv struct {
	directory string            // CA 目录地址
	cred      *acme.Credentials // DNS 账号凭据
	client    acmeIssuerClient  // ACME 客户端
}

// prepareACMEEnv 解析 CA 目录地址、DNS 账号凭据并构建 ACME 客户端。
//
// 三者都是本地操作（解密凭据 / 构造客户端），失败属于「配置不对」而不是
// 「CA 慢」，由任务的第一步单独承担，便于前端把进度与原因分开看。
func (s *Service) prepareACMEEnv(m *certificatedata.Certificate) (*acmeIssueEnv, error) {
	directory, err := acme.ACMECAFromModel(m)
	if err != nil {
		return nil, fmt.Errorf(`%w`, ErrInvalidInput)
	}
	cred, err := resolveDNSAccount(m.DNSAccountUuid)
	if err != nil {
		return nil, fmt.Errorf(`%w: %v`, ErrDNSAccountRequired, err)
	}
	client, err := acmeIssuer(directory)
	if err != nil {
		return nil, err
	}
	return &acmeIssueEnv{directory: directory, cred: cred, client: client}, nil
}

// obtainACME 向 CA 申请证书并把结果写回模型（返回证书私钥 PEM，不落库）。
//
// progress 为分阶段进度回调（可为 nil）：ACME 全程的账号注册、DNS 记录写入、
// 等待生效等阶段都会经由它上报，后台任务据此展示「签发到哪一步了」。
func (s *Service) obtainACME(ctx context.Context, m *certificatedata.Certificate,
	env *acmeIssueEnv, progress func(string)) (string, error) {
	result, err := env.client.Issue(ctx, &acme.IssueRequest{
		Domains:    m.DomainList(),
		Directory:  env.directory,
		Email:      m.ACMEEmail,
		KeyType:    m.KeyType,
		DNSAccount: env.cred,
		Progress:   progress,
	})
	if err != nil {
		s.recordIssueFailure(m, err)
		return ``, err
	}
	applyACMEResult(m, result)
	return result.KeyPEM, nil
}

// applyACMEResult 把 ACME 签发结果写回证书模型（不落库）
func applyACMEResult(m *certificatedata.Certificate, result *acme.IssueResult) {
	m.CertPEM = result.CertPEM
	m.Source = certificatedata.CertSourceACME
	m.Issuer = result.Issuer
	m.Serial = result.Serial
	m.Fingerprint = Fingerprint(result.Certificate)
	m.NotBefore = uint(result.NotBefore.Unix())
	m.NotAfter = uint(result.NotAfter.Unix())
	m.LastRenewed = uint(time.Now().Unix())
	m.LastError = ``
}

// recordIssueFailure 记录续期失败原因（仅针对已落库的证书，新签失败不产生脏数据）
func (s *Service) recordIssueFailure(m *certificatedata.Certificate, cause error) {
	if m.Uuid == `` {
		return
	}
	m.LastError = cause.Error()
	if len(m.LastError) > 500 {
		m.LastError = m.LastError[:500]
	}
	if err := certificateRepo.Update(m); err != nil {
		logger.Warn(`记录证书续期失败原因失败`, zap.String(`uuid`, m.Uuid), zap.Error(err))
	}
}

// rejectNonDomainInputs 拒绝 IP（ACME 只签发 DNS 标识）
func rejectNonDomainInputs(domains []string) error {
	for _, domain := range domains {
		if len(parseIPs([]string{domain})) > 0 {
			return fmt.Errorf(`%w: %s`, ErrInvalidDomainsForACME, domain)
		}
	}
	return nil
}
