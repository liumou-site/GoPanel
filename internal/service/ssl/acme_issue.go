// acme_issue.go 云平台证书的签发与续期（两条通道共用一套入口）。
//
// 与私有 CA 签发（ca.go）的区别：
//   - 证书由外部 CA 或云厂商证书服务签发，私钥仍由面板托管（0600 落盘）；
//   - 必须绑定一个云平台 DNS 账号：标准 ACME 通道用它做 DNS-01 验证，
//     云厂商通道用它调厂商自有证书接口；
//   - 续期不改变证书实体与站点引用关系，续期一次全部引用站点生效。
//
// 通道选择（见 prepareACMEEnv）：
//   - CA 是云厂商专属（aliyun_cas / tencent_ssl / huawei_ccm）→ 调该厂商证书接口，
//     其 DNS 记录与校验由厂商后端完成，面板不写 TXT；
//   - 其余 CA（Let's Encrypt / ZeroSSL / Google / 自定义网关）→ 标准 ACME 协议 + DNS-01。
package ssl

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	certificatedata "cnb.cool/liumou.site/GoPanel/internal/model/certificate"
	dnsaccountdata "cnb.cool/liumou.site/GoPanel/internal/model/dnsaccount"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"

	"cnb.cool/liumou.site/GoPanel/internal/service/dnsaccount"
	"cnb.cool/liumou.site/GoPanel/internal/service/ssl/acme"
	"cnb.cool/liumou.site/GoPanel/internal/service/ssl/certprovider"

	"go.uber.org/zap"

	"cnb.cool/liumou.site/GoPanel/internal/util"
)

// dnsAccountResolver DNS 账号凭据解析（由 service 包注入，避免包循环依赖）
var dnsAccountResolver func(uuid string) (*acme.Credentials, error)

// dnsAccountLoader 托管账号加载（校验渠道配对时需要渠道与厂商字段）
var dnsAccountLoader func(uuid string) (*dnsaccountdata.Account, error)

// RegisterDNSAccountResolver 注入 DNS 账号凭据解析实现（应用启动时调用一次）
func RegisterDNSAccountResolver(fn func(uuid string) (*acme.Credentials, error)) {
	dnsAccountResolver = fn
}

// RegisterDNSAccountLoader 注入托管账号加载实现（应用启动时调用一次）
func RegisterDNSAccountLoader(fn func(uuid string) (*dnsaccountdata.Account, error)) {
	dnsAccountLoader = fn
}

// resolveDNSAccount 解析 DNS 账号凭据
func resolveDNSAccount(uuid string) (*acme.Credentials, error) {
	if dnsAccountResolver == nil {
		return nil, ErrDNSAccountRequired
	}
	return dnsAccountResolver(uuid)
}

// dnsManagedAccountResolver 托管账号凭据解析（返回解密后的完整凭据）
var dnsManagedAccountResolver func(uuid string) (*dnsaccount.Credentials, error)

// RegisterDNSManagedAccountResolver 注入托管账号凭据解析实现（应用启动时调用一次）
func RegisterDNSManagedAccountResolver(fn func(uuid string) (*dnsaccount.Credentials, error)) {
	dnsManagedAccountResolver = fn
}

// resolveManagedAccount 解析托管账号的解密凭据（云厂商通道调厂商接口用）
func resolveManagedAccount(uuid string) (*dnsaccount.Credentials, error) {
	if dnsManagedAccountResolver == nil {
		return nil, ErrDNSAccountRequired
	}
	return dnsManagedAccountResolver(uuid)
}

// loadDNSAccount 读取托管账号（校验渠道配对用）
func loadDNSAccount(uuid string) (*dnsaccountdata.Account, error) {
	if dnsAccountLoader == nil {
		return nil, ErrDNSAccountRequired
	}
	return dnsAccountLoader(uuid)
}

// validateCAChannel 校验「证书所选 CA」与「所用账号绑定的渠道」是否配对。
//
// 用户的硬要求：选了某家云厂商就必须走该厂商自己的申请接口，不得借用别家的方式；
// 官方 CA（Let's Encrypt / ZeroSSL / Google）例外 —— 走标准 ACME 协议，任何账号都能用。
// 这里前置拦截，避免把「跨厂商调用」这种注定失败的请求发出去。
func validateCAChannel(ca, accountUUID string) error {
	account, err := loadDNSAccount(accountUUID)
	if err != nil {
		return fmt.Errorf(`%w: %v`, ErrDNSAccountRequired, err)
	}
	return certprovider.ValidateChannel(ca, account)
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
	if !validCAChoice(m.CA, m.CAEndpoint) {
		return nil, ErrInvalidInput
	}
	if err := validateCAChannel(m.CA, m.DNSAccountUuid); err != nil {
		return nil, err
	}
	return m, nil
}

// validCAChoice 校验 CA 选择：内置 CA（含云厂商专属通道）或自定义目录地址二选一
func validCAChoice(ca, endpoint string) bool {
	return certificatedata.ValidCA(ca) || strings.TrimSpace(endpoint) != ``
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
	if err := validateCAChannel(m.CA, m.DNSAccountUuid); err != nil {
		return nil, err
	}
	return m, nil
}

// applyProviderResult 把云厂商签发结果写回证书模型（不落库）
func applyProviderResult(m *certificatedata.Certificate, result *certprovider.IssueResult) {
	m.CertPEM = result.CertPEM
	m.Source = certificatedata.CertSourceACME
	m.Issuer = result.Issuer
	m.Serial = result.Serial
	applyLeafMeta(m, result.CertPEM, result.NotAfter)
}

// applyLeafMeta 由证书链补齐指纹与有效期（厂商返回的到期时间仅作兜底）
func applyLeafMeta(m *certificatedata.Certificate, chainPEM string, fallbackNotAfter int64) {
	leaf, err := parseCertificate([]byte(chainPEM))
	if err != nil {
		m.NotAfter = util.ToUint(fallbackNotAfter)
		m.LastRenewed = util.ToUint(time.Now().Unix())
		m.LastError = ``
		return
	}
	m.Fingerprint = Fingerprint(leaf)
	m.NotBefore = util.ToUint(leaf.NotBefore.Unix())
	m.NotAfter = util.ToUint(leaf.NotAfter.Unix())
	m.LastRenewed = util.ToUint(time.Now().Unix())
	m.LastError = ``
}

// applyACMEResult 把 ACME 签发结果写回证书模型（不落库）
func applyACMEResult(m *certificatedata.Certificate, result *acme.IssueResult) {
	m.CertPEM = result.CertPEM
	m.Source = certificatedata.CertSourceACME
	m.Issuer = result.Issuer
	m.Serial = result.Serial
	m.Fingerprint = Fingerprint(result.Certificate)
	m.NotBefore = util.ToUint(result.NotBefore.Unix())
	m.NotAfter = util.ToUint(result.NotAfter.Unix())
	m.LastRenewed = util.ToUint(time.Now().Unix())
	m.LastError = ``
}
