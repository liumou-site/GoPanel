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

	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"
	"cnb.cool/liumou178/GoPanel/internal/model/enum"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"cnb.cool/liumou178/GoPanel/internal/service/ssl/acme"
	"cnb.cool/liumou178/GoPanel/internal/service/ssl/certprovider"

	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// validateCAChannel 校验「证书所选 CA」与「所用账号绑定的渠道」是否配对。
//
// 用户的硬要求：选了某家云厂商就必须走该厂商自己的申请接口，不得借用别家的方式；
// 官方 CA（Let's Encrypt / ZeroSSL / Google）例外 —— 走标准 ACME 协议，任何账号都能用。
// 这里前置拦截，避免把「跨厂商调用」这种注定失败的请求发出去。
func validateCAChannel(ca, accountUUID string) error {
	account, err := loadDNSAccount(accountUUID)
	if err != nil {
		return fmt.Errorf(`%w: %w`, ErrDNSAccountRequired, err)
	}
	return certprovider.ValidateChannel(ca, account)
}

// ACMEInput 云平台签发入参
type ACMEInput struct {
	Name           string      `json:"name"`             // 证书名称
	Domains        []string    `json:"domains"`          // 域名列表
	CA             string      `json:"ca"`               // 使用的 CA 标识
	CAEndpoint     string      `json:"ca_endpoint"`      // CA API 端点
	DNSAccountUuid string      `json:"dns_account_uuid"` // DNS 解析账号 UUID
	Email          string      `json:"acme_email"`       // ACME 注册邮箱
	KeyType        string      `json:"key_type"`         // 密钥类型
	AutoRenew      enum.Switch `json:"auto_renew"`       // 自动续签开关
	Remark         string      `json:"remark"`           // 备注
}

// 业务错误哨兵
var (
	// ErrDNSAccountRequired 未选择云平台 DNS 账号
	ErrDNSAccountRequired = errors.New(`请选择用于 DNS-01 验证的云平台 DNS 账号`)
	// ErrInvalidDomainsForACME ACME 不支持的域名（IP 等）
	ErrInvalidDomainsForACME = errors.New(`云平台签发仅支持域名，不支持 IP 地址`)
	// ErrChannelMismatch 账号绑定的证书渠道与所选 CA 不匹配（供 handler 映射 400 并透传原因）
	ErrChannelMismatch = certprovider.ErrChannelMismatch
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

// prepareACMEIssue 校验签发入参并构造证书模型（不落库）。
//
// 校验顺序：容易改的入参 → 环境前置条件（DNS 账号可用）→ 与数据库的一致性
// （重名）→ 与所选 CA 的配对。前置条件排在靠前：它是「环境没准备好」，
// 比「名字重复」更该先被看见，也更容易被忽略。
func (s *Service) prepareACMEIssue(in *ACMEInput) (*certificatedata.Certificate, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.CAEndpoint = strings.TrimSpace(in.CAEndpoint)
	in.Email = strings.TrimSpace(in.Email)
	if strings.Compare(in.Name, ``) == 0 {
		return nil, fmt.Errorf(`%w: 证书名称不能为空`, ErrInvalidInput)
	}
	if len(in.Domains) == 0 {
		return nil, fmt.Errorf(`%w: 至少填写一个域名`, ErrInvalidInput)
	}
	if strings.Compare(in.DNSAccountUuid, ``) == 0 {
		return nil, ErrDNSAccountRequired
	}
	if err := rejectNonDomainInputs(in.Domains); err != nil {
		return nil, err
	}
	// DNS 账号的前置校验：不存在 / 已停用都拦在这里，别让用户等一个注定
	// 失败的后台任务。渠道配对校验（validateCAChannel）在其后单独做。
	if err := checkDNSAccount(in.DNSAccountUuid); err != nil {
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
		return nil, fmt.Errorf(`%w: 请选择有效的 CA 或填写自定义 ACME 目录地址`, ErrInvalidInput)
	}
	if err := validateCAChannel(m.CA, m.DNSAccountUuid); err != nil {
		return nil, err
	}
	return m, nil
}

// validCAChoice 校验 CA 选择：内置 CA（含云厂商专属通道）或自定义目录地址二选一
func validCAChoice(ca, endpoint string) bool {
	return certificatedata.ValidCA(ca) || strings.Compare(strings.TrimSpace(endpoint), ``) != 0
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
	refreshPanelTLS(m)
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
	if strings.Compare(m.Source, certificatedata.CertSourceACME) != 0 {
		return nil, fmt.Errorf(`%w: 仅云平台签发的证书支持该续期方式`, ErrInvalidInput)
	}
	if len(domains) > 0 {
		if err := rejectNonDomainInputs(domains); err != nil {
			return nil, err
		}
		m.Domains = certificatedata.NormalizeDomains(strings.Join(domains, `,`))
	}
	// 续期同样要过 DNS 账号前置：账号可能在签发之后被删除或停用，
	// 此时等 DNS-01 跑完再说「失败」既浪费一次 CA 速率配额，也让人不知所措。
	if err := checkDNSAccount(m.DNSAccountUuid); err != nil {
		return nil, err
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
