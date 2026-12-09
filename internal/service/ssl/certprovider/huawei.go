// huawei.go 华为云 SSL 证书管理服务（CCM/SCM）适配器。
//
// 走 huaweicloud-sdk-go-v3 的 scm 服务（AK/SK 签名由 SDK 完成）：
// ApplyCertificate 申请 DV 证书 → ShowCertificate 查询状态 →
// 状态 ISSUED 时 ExportCertificate 取回证书与私钥。
// auto_dns_auth 交给厂商侧自动完成 DNS 校验（域名在华为云 DNS 时全自动）。
package certprovider

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/huaweicloud/huaweicloud-sdk-go-v3/core/auth/basic"
	sdkconfig "github.com/huaweicloud/huaweicloud-sdk-go-v3/core/config"
	scm "github.com/huaweicloud/huaweicloud-sdk-go-v3/services/scm/v3"
	"github.com/huaweicloud/huaweicloud-sdk-go-v3/services/scm/v3/model"
	scmregion "github.com/huaweicloud/huaweicloud-sdk-go-v3/services/scm/v3/region"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"
)

// huaweiDefaultRegion 华为云默认地域（账号可另行指定）
const huaweiDefaultRegion = `cn-north-4`

// 华为云证书状态（ShowCertificate.Status）
const (
	huaweiStateIssued   = `ISSUED`   // 已签发
	huaweiStateChecking = `CHECKING` // 审核中
	huaweiStatePaid     = `PAID`     // 待申请
)

// 华为云免费 DV 证书的域名验证方式：DNS 自动验证
const huaweiDomainMethod = `DNS`

// huaweiCCM 华为云证书服务适配器
type huaweiCCM struct {
	client *scm.ScmClient // 官方 SDK 客户端
}

// newHuaweiCCM 由 AK/SK + 地域构建 SDK 客户端
func newHuaweiCCM(cred *Credentials) (*huaweiCCM, error) {
	regionID := strings.TrimSpace(cred.Region)
	if strings.Compare(regionID, ``) == 0 {
		regionID = huaweiDefaultRegion
	}
	region, err := scmregion.SafeValueOf(regionID)
	if err != nil {
		return nil, fmt.Errorf(`华为云证书服务地域 %q 不受支持: %w`, regionID, err)
	}
	auth, err := basic.NewCredentialsBuilder().
		WithAk(cred.AccessKey).WithSk(cred.AccessSecret).SafeBuild()
	if err != nil {
		return nil, fmt.Errorf(`华为云证书服务凭据构建失败: %w`, err)
	}
	hcClient, err := scm.ScmClientBuilder().
		WithRegion(region).WithCredential(auth).
		WithHttpConfig(huaweiHttpConfig()).
		SafeBuild()
	if err != nil {
		return nil, fmt.Errorf(`华为云证书服务客户端构建失败: %w`, err)
	}
	return &huaweiCCM{client: scm.NewScmClient(hcClient)}, nil
}

// huaweiHttpConfig 面板配置了「代理地址」时注入 SDK 的 HTTP 代理
// （客户端按次构建，读取即时生效）；未配置返回 nil（builder 用默认配置）。
// 与 acme/provider_huawei.go 同构 —— 两个包无法共享 SDK 结构体的私有构造。
func huaweiHttpConfig() *sdkconfig.HttpConfig {
	u := httpx.CurrentProxy()
	if u == nil {
		return nil
	}
	p := sdkconfig.NewProxy().WithSchema(u.Scheme).WithHost(u.Hostname()).WithPort(huaweiProxyPort(u))
	if u.User != nil {
		pass, _ := u.User.Password()
		p.WithUsername(u.User.Username()).WithPassword(pass)
	}
	return sdkconfig.DefaultHttpConfig().WithProxy(p)
}

// huaweiProxyPort 代理端口（缺省按协议给常见默认值，避免 0 端口）。
func huaweiProxyPort(u *url.URL) int {
	if port := u.Port(); strings.Compare(port, ``) != 0 {
		portNum, _ := strconv.Atoi(port)
		return portNum
	}
	if strings.EqualFold(u.Scheme, `https`) {
		return 443
	}
	return 80
}

// Name 厂商展示名
func (h *huaweiCCM) Name() string { return `华为云 SSL 证书服务` }

// Apply 申请 DV 证书，返回证书 ID（后续按 ID 查询与导出）
func (h *huaweiCCM) Apply(ctx context.Context, req *IssueRequest) (string, error) {
	domains := DomainList(req.Domains)
	if len(domains) == 0 {
		return ``, ErrNeedDomain
	}
	email := contactEmail(req.Email)
	autoDNS := true
	body := &model.ApplyCertificateRequestBody{
		Domain:                 domains[0],
		ApplicantName:          huaweiApplicantName,
		ApplicantPhone:         aliyunPlaceholderPhone,
		ApplicantEmail:         email,
		ContactEmail:           &email,
		AutoDnsAuth:            &autoDNS,
		AgreePrivacyProtection: true,
		DomainMethod:           huaweiDomainMethod,
	}
	if len(domains) > 1 {
		sans := strings.Join(domains[1:], `,`)
		body.Sans = &sans
	}
	resp, err := h.client.ApplyCertificate(&model.ApplyCertificateRequest{Body: body})
	if err != nil {
		return ``, hwCCMError(err)
	}
	if resp == nil || strings.Compare(strings.TrimSpace(hStrValue(resp.RequestInfo)), ``) == 0 {
		return ``, fmt.Errorf(`华为云证书服务未返回证书 ID`)
	}
	return strings.TrimSpace(hStrValue(resp.RequestInfo)), nil
}

// huaweiApplicantName 申请主体名称（面板不收集实名信息，用固定占位值）
const huaweiApplicantName = `GoPanel`

// Wait 轮询证书状态直到 ISSUED 后导出证书与私钥
func (h *huaweiCCM) Wait(ctx context.Context, orderID string, req *IssueRequest) (*IssueResult, error) {
	req.report(`华为云证书 %s 已提交申请，等待厂商完成域名校验与签发`, orderID)
	if err := waitOrder(ctx, req, orderID, func() (*IssueResult, string, error) {
		return h.poll(orderID)
	}); err != nil {
		return nil, err
	}
	result, status, err := h.poll(orderID)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, fmt.Errorf(`华为云证书服务尚未签发完成（状态：%s），请稍后在证书中心重新签发`, status)
	}
	return result, nil
}

// poll 查询一次证书：状态 ISSUED 时导出证书与私钥
func (h *huaweiCCM) poll(certID string) (*IssueResult, string, error) {
	resp, err := h.client.ShowCertificate(&model.ShowCertificateRequest{CertificateId: certID})
	if err != nil {
		return nil, ``, hwCCMError(err)
	}
	if resp == nil || strings.Compare(strings.TrimSpace(hStrValue(resp.Id)), ``) == 0 {
		return nil, ``, fmt.Errorf(`华为云证书 %s 不存在`, certID)
	}
	status := strings.ToUpper(strings.TrimSpace(hStrValue(resp.Status)))
	if !strings.EqualFold(status, huaweiStateIssued) {
		return nil, huaweiStateText(status), nil
	}
	exported, err := h.client.ExportCertificate(&model.ExportCertificateRequest{CertificateId: certID})
	if err != nil {
		return nil, status, hwCCMError(err)
	}
	if exported == nil {
		return nil, status, fmt.Errorf(`华为云证书服务未返回导出结果`)
	}
	cert := strings.TrimSpace(hStrValue(exported.Certificate) + hStrValue(exported.CertificateChain))
	return parseSignedResult(cert, hStrValue(exported.PrivateKey), status)
}

// huaweiStateText 证书状态展示文本
func huaweiStateText(status string) string {
	switch status {
	case huaweiStateChecking:
		return `审核中`
	case huaweiStatePaid:
		return `待申请`
	default:
		return status
	}
}

// hwCCMError 华为云 SDK 错误统一转译
func hwCCMError(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf(`华为云证书服务接口失败: %w`, err)
}

// hStrValue 华为 SDK 响应字段的指针取值辅助
func hStrValue(v *string) string {
	if v == nil {
		return ``
	}
	return *v
}
