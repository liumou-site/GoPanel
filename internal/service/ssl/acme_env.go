// acme_env.go 云平台签发的执行环境准备：按证书所选 CA 选通道并构造客户端。
//
// 两条通道各自只需要自己那点东西，因此这里只做「选哪条 + 备料」，
// 实际签发在 acme_issue.go 的 obtainACME 里分流。
package ssl

import (
	"context"
	"fmt"

	certificatedata "cnb.cool/liumou.site/GoPanel/internal/model/certificate"

	"cnb.cool/liumou.site/GoPanel/internal/service/dnsaccount"
	"cnb.cool/liumou.site/GoPanel/internal/service/ssl/acme"
	"cnb.cool/liumou.site/GoPanel/internal/service/ssl/certprovider"
)

// providerSigner 云厂商证书服务客户端工厂（测试可替换为桩实现）
var providerSigner = certprovider.NewSigner

// acmeIssueEnv 一次签发的执行环境（准备阶段产物）。
//
// 只装两条通道自己的客户端，具体走哪条由 ca 决定（见 prepareACMEEnv）：
//   - 云厂商通道：provider 非空、directory 为空，签发不经过 CA 目录；
//   - 标准 ACME 通道：directory + client，DNS 记录由面板写入并等生效。
type acmeIssueEnv struct {
	ca        string                  // 本环境对应的 CA 标识（日志与排障用）
	directory string                  // CA 目录地址（标准 ACME 通道）
	cred      *acme.Credentials       // DNS 账号凭据（标准 ACME 通道的 DNS-01）
	account   *dnsaccount.Credentials // 托管账号凭据（云厂商通道调厂商接口用）
	client    acmeIssuerClient        // ACME 客户端（标准 ACME 通道）
	provider  certprovider.Signer     // 云厂商证书服务客户端（云厂商通道）
}

// prepareACMEEnv 按证书所选 CA 准备执行环境。
//
// 这些都是本地操作（解密凭据 / 构造客户端），失败属于「配置不对」而不是
// 「CA 慢」，由任务的第一步单独承担，便于前端把进度与原因分开看。
//
// 分发规则：CA 是云厂商专属通道且账号确实绑定了该渠道 → 走厂商自有接口；
// 否则走标准 ACME 协议（官方 CA / 自定义网关都在这条路上）。
func (s *Service) prepareACMEEnv(m *certificatedata.Certificate) (*acmeIssueEnv, error) {
	if certificatedata.CAManagedByProvider(m.CA) {
		return s.prepareProviderEnv(m)
	}
	return s.prepareStandardEnv(m)
}

// prepareStandardEnv 标准 ACME 通道：CA 目录地址 + DNS 账号 DNS-01 凭据
func (s *Service) prepareStandardEnv(m *certificatedata.Certificate) (*acmeIssueEnv, error) {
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
	return &acmeIssueEnv{
		ca: m.CA, directory: directory, cred: cred, client: client,
	}, nil
}

// prepareProviderEnv 云厂商通道：只用该厂商的证书接口，不构造任何 ACME 客户端。
//
// 这里再挡一次跨厂商组合：账号渠道与 CA 不配对时直接拒绝，避免请求发到厂商侧
// 才因为「域名不在本账号下」报一堆看不懂的错误。
func (s *Service) prepareProviderEnv(m *certificatedata.Certificate) (*acmeIssueEnv, error) {
	if err := validateCAChannel(m.CA, m.DNSAccountUuid); err != nil {
		return nil, err
	}
	cred, err := resolveManagedAccount(m.DNSAccountUuid)
	if err != nil {
		return nil, fmt.Errorf(`%w: %v`, ErrDNSAccountRequired, err)
	}
	signer, err := providerSigner(cred)
	if err != nil {
		return nil, err
	}
	return &acmeIssueEnv{ca: m.CA, provider: signer}, nil
}

// obtainACME 向所选通道申请证书并把结果写回模型（返回证书私钥 PEM，不落库）。
//
// progress 为分阶段进度回调（可为 nil）：ACME 的账号注册 / DNS 记录写入 / 等待生效，
// 以及云厂商通道的订单提交与轮询，都会经由它上报，后台任务据此展示「签发到哪一步了」。
func (s *Service) obtainACME(ctx context.Context, m *certificatedata.Certificate,
	env *acmeIssueEnv, progress func(string)) (string, error) {
	if env.provider != nil {
		return s.obtainFromProvider(ctx, m, env, progress)
	}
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

// obtainFromProvider 走云厂商自有证书接口签发。
//
// 与 ACME 通道的差别：域名验证与签发都在厂商后端完成，面板只提交订单并轮询，
// 因此这条路上不需要写 TXT、也不需要等 DNS 生效 —— 这也是它更稳的原因。
func (s *Service) obtainFromProvider(ctx context.Context, m *certificatedata.Certificate,
	env *acmeIssueEnv, progress func(string)) (string, error) {
	req := &certprovider.IssueRequest{
		Domains:  m.DomainList(),
		Email:    m.ACMEEmail,
		Progress: progress,
	}
	report := func(format string, args ...any) {
		if progress != nil {
			progress(fmt.Sprintf(format, args...))
		}
	}
	report(`使用云厂商自有证书接口：%s（不走 CA 目录，最长网络链路在厂商侧）`,
		env.provider.Name())
	orderID, err := env.provider.Apply(ctx, req)
	if err != nil {
		s.recordIssueFailure(m, err)
		return ``, err
	}
	result, err := env.provider.Wait(ctx, orderID, req)
	if err != nil {
		s.recordIssueFailure(m, err)
		return ``, err
	}
	applyProviderResult(m, result)
	return result.KeyPEM, nil
}
