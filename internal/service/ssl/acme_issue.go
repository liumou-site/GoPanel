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
var dnsAccountResolver func(id uint) (*acme.Credentials, error)

// RegisterDNSAccountResolver 注入 DNS 账号凭据解析实现（应用启动时调用一次）
func RegisterDNSAccountResolver(fn func(id uint) (*acme.Credentials, error)) {
	dnsAccountResolver = fn
}

// resolveDNSAccount 解析 DNS 账号凭据
func resolveDNSAccount(id uint) (*acme.Credentials, error) {
	if dnsAccountResolver == nil {
		return nil, ErrDNSAccountRequired
	}
	return dnsAccountResolver(id)
}

// ACMEInput 云平台签发入参
type ACMEInput struct {
	Name         string   `json:"name"`           // 证书名称
	Domains      []string `json:"domains"`        // 域名列表
	CA           string   `json:"ca"`             // 使用的 CA 标识
	CAEndpoint   string   `json:"ca_endpoint"`    // CA API 端点
	DNSAccountId uint     `json:"dns_account_id"` // DNS 解析账号 ID
	Email        string   `json:"acme_email"`     // ACME 注册邮箱
	KeyType      string   `json:"key_type"`       // 密钥类型
	AutoRenew    string   `json:"auto_renew"`     // 自动续签开关
	Remark       string   `json:"remark"`         // 备注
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

// IssueACME 通过云平台（ACME 协议）签发证书。
//
// 流程：校验入参 → 解析 CA 目录地址 → 解密 DNS 账号凭据 → DNS-01 签发 → 落库落盘。
func (s *Service) IssueACME(ctx context.Context, in *ACMEInput) (*certificatedata.SSLCertView, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.CAEndpoint = strings.TrimSpace(in.CAEndpoint)
	in.Email = strings.TrimSpace(in.Email)
	if in.Name == `` || len(in.Domains) == 0 {
		return nil, ErrInvalidInput
	}
	if in.DNSAccountId == 0 {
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
		Name:         in.Name,
		Domains:      strings.Join(in.Domains, `,`),
		Source:       certificatedata.CertSourceACME,
		CA:           in.CA,
		CAEndpoint:   in.CAEndpoint,
		DNSAccountId: in.DNSAccountId,
		ACMEEmail:    in.Email,
		KeyType:      in.KeyType,
		AutoRenew:    in.AutoRenew,
		Remark:       in.Remark,
	}
	m.ApplyDefaults()
	if !certificatedata.ValidCertSource(m.Source) || !certificatedata.ValidCA(m.CA) && m.CAEndpoint == `` {
		return nil, ErrInvalidInput
	}
	keyPEM, err := s.issueACMEInto(ctx, m)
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
		zap.Uint(`id`, m.Id), zap.String(`name`, m.Name),
		zap.String(`ca`, m.CA), zap.String(`domains`, m.Domains))
	return s.Get(m.Id)
}

// RenewACME 续期云平台证书（沿用原实体，域名变更时同步更新）
func (s *Service) RenewACME(ctx context.Context, id uint, domains []string) (*certificatedata.SSLCertView, error) {
	m, err := certificateRepo.GetBy(&certificatedata.QueryRequest{ID: &id})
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
	keyPEM, err := s.issueACMEInto(ctx, m)
	if err != nil {
		return nil, err
	}
	setCertificateKey(m, keyPEM)
	if err := certificateRepo.Update(m); err != nil {
		return nil, err
	}
	logger.Info(`云平台续期证书成功`,
		zap.Uint(`id`, m.Id), zap.String(`name`, m.Name), zap.Uint(`not_after`, m.NotAfter))
	return s.Get(m.Id)
}

// issueACMEInto 执行签发并把结果写回模型（不落库，由调用方决定新增或更新）。
//
// 返回值为证书私钥 PEM：私钥不进入数据表，由调用方在拿到主键后写入
// data/ssl/keys/<id>.key（0600）。失败时不落库，仅把失败原因回写到已存在的
// 证书记录（LastError）便于前端展示与排障。
func (s *Service) issueACMEInto(ctx context.Context, m *certificatedata.Certificate) (string, error) {
	directory, err := acme.ACMECAFromModel(m)
	if err != nil {
		return ``, fmt.Errorf(`%w`, ErrInvalidInput)
	}
	cred, err := resolveDNSAccount(m.DNSAccountId)
	if err != nil {
		return ``, fmt.Errorf(`%w: %v`, ErrDNSAccountRequired, err)
	}
	client, err := acmeIssuer(directory)
	if err != nil {
		return ``, err
	}
	result, err := client.Issue(ctx, &acme.IssueRequest{
		Domains:    m.DomainList(),
		Directory:  directory,
		Email:      m.ACMEEmail,
		KeyType:    m.KeyType,
		DNSAccount: cred,
	})
	if err != nil {
		s.recordIssueFailure(m, err)
		return ``, err
	}
	m.CertPEM = result.CertPEM
	m.Source = certificatedata.CertSourceACME
	m.Issuer = result.Issuer
	m.Serial = result.Serial
	m.Fingerprint = Fingerprint(result.Certificate)
	m.NotBefore = uint(result.NotBefore.Unix())
	m.NotAfter = uint(result.NotAfter.Unix())
	m.LastRenewed = uint(time.Now().Unix())
	m.LastError = ``
	return result.KeyPEM, nil
}

// recordIssueFailure 记录续期失败原因（仅针对已落库的证书，新签失败不产生脏数据）
func (s *Service) recordIssueFailure(m *certificatedata.Certificate, cause error) {
	if m.Id == 0 {
		return
	}
	m.LastError = cause.Error()
	if len(m.LastError) > 500 {
		m.LastError = m.LastError[:500]
	}
	if err := certificateRepo.Update(m); err != nil {
		logger.Warn(`记录证书续期失败原因失败`, zap.Uint(`id`, m.Id), zap.Error(err))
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
