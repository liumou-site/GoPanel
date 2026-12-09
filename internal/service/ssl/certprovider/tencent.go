// tencent.go 腾讯云 SSL 证书服务适配器。
//
// 走 tencentcloud-sdk-go 的 ssl 服务（TC3-HMAC-SHA256 签名由 SDK 完成）：
// ApplyCertificate 提交 DV 证书申请 → DescribeCertificateDetail 查询状态 →
// 状态 1（已签发）时取回证书与私钥。
// 域名解析在腾讯云 DNSPod 时用 DNS_AUTO 由厂商侧自动完成校验。
package certprovider

import (
	"context"
	"fmt"
	"strings"

	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	tcerrors "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/errors"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
	ssl "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/ssl/v20191205"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"
)

// tencentSSLEndpoint 腾讯云 SSL 服务端点
const tencentSSLEndpoint = `ssl.tencentcloudapi.com`

// 腾讯云证书状态（DescribeCertificateDetail.Status）
const (
	tencentStateIssued uint64 = 1 // 已签发
)

// 域名验证方式：DNS 自动验证（域名需托管在同一腾讯云账号的云解析）
const tencentAuthDNSAuto = `DNS_AUTO`

// 免费 DV 证书套餐类型（TrustAsia C1 DV Free）
const tencentFreePackageType = `83`

// tencentSSL 腾讯云 SSL 证书服务适配器
type tencentSSL struct {
	client *ssl.Client // 官方 SDK 客户端
}

// newTencentSSL 由 SecretId/SecretKey 构建客户端
func newTencentSSL(cred *Credentials) (*tencentSSL, error) {
	cpf := profile.NewClientProfile()
	cpf.HttpProfile.Endpoint = tencentSSLEndpoint
	// 面板配置了「代理地址」时注入（客户端按次构建，读取即时生效）
	cpf.HttpProfile.Proxy = httpx.CurrentProxyURL()
	client, err := ssl.NewClient(
		common.NewCredential(cred.AccessKey, cred.AccessSecret), ``, cpf)
	if err != nil {
		return nil, fmt.Errorf(`初始化腾讯云 SSL SDK 失败: %w`, err)
	}
	return &tencentSSL{client: client}, nil
}

// Name 厂商展示名
func (t *tencentSSL) Name() string { return `腾讯云 SSL 证书服务` }

// Apply 提交免费 DV 证书申请，返回证书 ID
func (t *tencentSSL) Apply(ctx context.Context, req *IssueRequest) (string, error) {
	domains := DomainList(req.Domains)
	if len(domains) == 0 {
		return ``, ErrNeedDomain
	}
	email := contactEmail(req.Email)
	authMethod := tencentAuthDNSAuto
	body := &ssl.ApplyCertificateRequest{
		DvAuthMethod: &authMethod,
		DomainName:   &domains[0],
		PackageType:  strPtr(tencentFreePackageType),
		ContactEmail: &email,
	}
	resp, err := t.client.ApplyCertificateWithContext(ctx, body)
	if err != nil {
		return ``, tcSSLError(err)
	}
	if resp.Response == nil || resp.Response.CertificateId == nil ||
		strings.Compare(strings.TrimSpace(*resp.Response.CertificateId), ``) == 0 {
		return ``, fmt.Errorf(`腾讯云 SSL 未返回证书 ID`)
	}
	return strings.TrimSpace(*resp.Response.CertificateId), nil
}

// Wait 轮询证书状态（1=已签发）后取回证书与私钥
func (t *tencentSSL) Wait(ctx context.Context, orderID string, req *IssueRequest) (*IssueResult, error) {
	req.report(`腾讯云 SSL 证书订单 %s 已提交，等待厂商完成域名校验与签发`, orderID)
	if err := waitOrder(ctx, req, orderID, func() (*IssueResult, string, error) {
		return t.poll(ctx, orderID)
	}); err != nil {
		return nil, err
	}
	result, status, err := t.poll(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, fmt.Errorf(`腾讯云 SSL 尚未签发完成（状态：%s），请稍后在证书中心重新签发`, status)
	}
	return result, nil
}

// poll 查询一次证书详情：状态 1（已签发）时取回证书与私钥
func (t *tencentSSL) poll(ctx context.Context, certID string) (*IssueResult, string, error) {
	resp, err := t.client.DescribeCertificateDetailWithContext(ctx,
		&ssl.DescribeCertificateDetailRequest{CertificateId: &certID})
	if err != nil {
		return nil, ``, tcSSLError(err)
	}
	detail := resp.Response
	if detail == nil || detail.CertificateId == nil {
		return nil, ``, fmt.Errorf(`腾讯云 SSL 证书 %s 不存在`, certID)
	}
	status := tcStatusText(detail.Status)
	if detail.Status == nil || *detail.Status != tencentStateIssued {
		return nil, status, nil
	}
	result, err := parseResult(tcStr(detail.CertificatePublicKey), tcStr(detail.CertificatePrivateKey))
	if err != nil {
		return nil, status, err
	}
	return result, status, nil
}

// tcStatusText 腾讯云证书状态码展示文本
func tcStatusText(status *uint64) string {
	if status == nil {
		return `未知`
	}
	switch *status {
	case 0:
		return `审核中`
	case 1:
		return `已签发`
	case 2:
		return `审核失败`
	case 3:
		return `已过期`
	case 4:
		return `已添加至云资源`
	case 5:
		return `待提交`
	default:
		return fmt.Sprintf(`状态码 %d`, *status)
	}
}

// tcSSLError 腾讯云 SDK 错误统一转译（保留厂商错误码便于定位）
func tcSSLError(err error) error {
	if err == nil {
		return nil
	}
	var sdkErr *tcerrors.TencentCloudSDKError
	if errorsAs(err, &sdkErr) && sdkErr != nil {
		return fmt.Errorf(`腾讯云 SSL 接口失败: %s (%s)`, sdkErr.Message, sdkErr.Code)
	}
	return fmt.Errorf(`腾讯云 SSL 接口失败: %w`, err)
}

// tcStr / strPtr 指针辅助
func tcStr(v *string) string {
	if v == nil {
		return ``
	}
	return *v
}

func strPtr(v string) *string { return &v }
