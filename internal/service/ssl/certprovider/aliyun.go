// aliyun.go 阿里云数字证书管理服务（CAS）适配器。
//
// 走 alibabacloud-go/cas-20200407 官方 SDK（RPC 签名由 SDK 完成）：
// CreateCertificateRequest 提交申请 → DescribeCertificateState 查询进度 →
// 状态为 certificate（已签发）时取回证书与私钥。域名解析在同一阿里云账号下时，
// 由 CAS 侧自动完成 DNS 校验，面板无需写 TXT 记录。
package certprovider

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	cas "github.com/alibabacloud-go/cas-20200407/v4/client"
	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	"github.com/alibabacloud-go/tea/tea"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"
)

// aliyunCASHost CAS 服务端点（国内站点）
const aliyunCASHost = `cas.aliyuncs.com`

// aliyunPlaceholderPhone 阿里云申请接口要求联系人手机号，面板不收集手机号，
// 用固定占位值满足参数校验（不影响证书本身与到期通知邮箱）
const aliyunPlaceholderPhone = `13800000000`

// 阿里云订单状态（DescribeCertificateState.Type）
const (
	aliyunStateCertificate = `certificate`   // 已签发
	aliyunStateVerify      = `domain_verify` // 待域名验证
	aliyunStateProcess     = `process`       // 审核中
)

// 签发方式：DNS 自动验证（域名在本账号云解析时全自动）
const aliyunValidateDNS = `DNS`

// aliyunCAS 阿里云证书服务适配器
type aliyunCAS struct {
	client *cas.Client // 官方 SDK 客户端
}

// newAliyunCAS 由 AccessKey/Secret 构建 SDK 客户端
func newAliyunCAS(cred *Credentials) (*aliyunCAS, error) {
	cfg := &openapi.Config{
		AccessKeyId:     tea.String(cred.AccessKey),
		AccessKeySecret: tea.String(cred.AccessSecret),
		Endpoint:        tea.String(aliyunCASHost),
	}
	if proxy := httpx.CurrentProxyURL(); strings.Compare(proxy, ``) != 0 {
		cfg.HttpProxy, cfg.HttpsProxy = tea.String(proxy), tea.String(proxy)
	}
	client, err := cas.NewClient(cfg)
	if err != nil {
		return nil, fmt.Errorf(`初始化阿里云证书服务 SDK 失败: %w`, err)
	}
	return &aliyunCAS{client: client}, nil
}

// Name 厂商展示名
func (a *aliyunCAS) Name() string { return `阿里云数字证书服务` }

// Apply 提交证书申请，返回阿里云订单号
func (a *aliyunCAS) Apply(_ context.Context, req *IssueRequest) (string, error) {
	domains := DomainList(req.Domains)
	if len(domains) == 0 {
		return ``, ErrNeedDomain
	}
	email := contactEmail(req.Email)
	body := (&cas.CreateCertificateRequestRequest{}).
		SetUsername(email).
		SetPhone(aliyunPlaceholderPhone).
		SetEmail(email).
		SetValidateType(aliyunValidateDNS).
		SetDomain(strings.Join(domains, `,`))
	resp, err := a.client.CreateCertificateRequest(body)
	if err != nil {
		return ``, aliCASError(err)
	}
	if resp.Body == nil || tea.Int64Value(resp.Body.OrderId) == 0 {
		return ``, fmt.Errorf(`阿里云证书服务未返回订单号`)
	}
	return strconv.FormatInt(tea.Int64Value(resp.Body.OrderId), 10), nil
}

// Wait 轮询订单直到签发完成并取回证书
func (a *aliyunCAS) Wait(ctx context.Context, orderID string, req *IssueRequest) (*IssueResult, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(orderID), 10, 64)
	if err != nil {
		return nil, fmt.Errorf(`阿里云证书订单号 %q 非法`, orderID)
	}
	req.report(`阿里云证书订单 %s 已提交，等待厂商完成域名校验与签发`, orderID)
	if err := waitOrder(ctx, req, orderID, func() (*IssueResult, string, error) {
		return a.poll(id)
	}); err != nil {
		return nil, err
	}
	result, status, err := a.poll(id)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, fmt.Errorf(`阿里云证书服务尚未签发完成（状态：%s），请稍后在证书中心重新签发`, status)
	}
	return result, nil
}

// poll 查询一次订单进度：状态 certificate 时取回证书与私钥
func (a *aliyunCAS) poll(id int64) (*IssueResult, string, error) {
	resp, err := a.client.DescribeCertificateState(
		(&cas.DescribeCertificateStateRequest{}).SetOrderId(id))
	if err != nil {
		return nil, ``, aliCASError(err)
	}
	body := resp.Body
	if body == nil {
		return nil, ``, fmt.Errorf(`阿里云证书订单 %d 不存在`, id)
	}
	state := strings.TrimSpace(tea.StringValue(body.Type))
	if !strings.EqualFold(state, aliyunStateCertificate) {
		return nil, aliyunStateText(state, body), nil
	}
	result, err := parseResult(tea.StringValue(body.Certificate), tea.StringValue(body.PrivateKey))
	if err != nil {
		return nil, state, err
	}
	return result, state, nil
}

// aliyunStateText 订单状态展示文本（待验证时带上阿里云给出的记录信息，便于排障）
func aliyunStateText(state string, body *cas.DescribeCertificateStateResponseBody) string {
	switch state {
	case aliyunStateVerify:
		return fmt.Sprintf(`待域名验证（%s 记录 %s 值 %s）`,
			tea.StringValue(body.RecordType), tea.StringValue(body.RecordDomain),
			tea.StringValue(body.RecordValue))
	case aliyunStateProcess:
		return `审核中`
	default:
		return state
	}
}

// aliCASError 阿里云 SDK 错误统一转译（保留厂商错误码便于定位）
func aliCASError(err error) error {
	if err == nil {
		return nil
	}
	var sdkErr *tea.SDKError
	if errorsAs(err, &sdkErr) && sdkErr != nil {
		return fmt.Errorf(`阿里云证书服务接口失败: %s (%s)`,
			tea.StringValue(sdkErr.Message), tea.StringValue(sdkErr.Code))
	}
	return fmt.Errorf(`阿里云证书服务接口失败: %w`, err)
}
