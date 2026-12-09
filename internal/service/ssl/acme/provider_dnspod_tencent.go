// provider_dnspod_tencent.go 腾讯云 DNSPod 适配器（API 3.0，官方 SDK）。
//
// 腾讯云控制台创建的 SecretId（AKID 开头）/SecretKey 走 dnspod.tencentcloudapi.com
// 的 API 3.0（TC3-HMAC-SHA256 签名），签名由官方 SDK 完成，不再手写。
package acme

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	tcerrors "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/errors"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
	dnspod "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/dnspod/v20210323"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"
)

// tencentDnspod 腾讯云 DNSPod 适配器
type tencentDnspod struct {
	client *dnspod.Client // 官方 SDK 客户端
}

// newTencentDnspod 由腾讯云 SecretId/SecretKey 构建客户端
func newTencentDnspod(cred *Credentials) (*tencentDnspod, error) {
	cpf := profile.NewClientProfile()
	cpf.HttpProfile.Endpoint = `dnspod.tencentcloudapi.com`
	// 面板配置了「代理地址」时注入（客户端按次构建，读取即时生效）
	cpf.HttpProfile.Proxy = httpx.CurrentProxyURL()
	client, err := dnspod.NewClient(
		common.NewCredential(cred.AccessKey, cred.AccessSecret), ``, cpf)
	if err != nil {
		return nil, fmt.Errorf(`初始化腾讯云 DNSPod SDK 失败: %w`, err)
	}
	return &tencentDnspod{client: client}, nil
}

// tcErr 腾讯云 SDK 错误统一转译（保留厂商原始错误码便于定位）
func tcErr(err error) error {
	var sdkErr *tcerrors.TencentCloudSDKError
	if errors.As(err, &sdkErr) {
		return fmt.Errorf(`腾讯云 DNSPod 接口失败: %s (%s)`, sdkErr.Message, sdkErr.Code)
	}
	return err
}

// tcNotFound 资源不存在类错误（查询无记录 / 删除已消失的记录）
func tcNotFound(err error) bool {
	var sdkErr *tcerrors.TencentCloudSDKError
	if !errors.As(err, &sdkErr) {
		return false
	}
	if strings.HasPrefix(sdkErr.Code, `ResourceNotFound`) {
		return true
	}
	// 记录已被删除后再次删除时返回「记录编号错误」
	return strings.Compare(sdkErr.Code, `InvalidParameter.RecordIdInvalid`) == 0
}

// verify 连通性校验：列出账号下的域名（只读）
func (t *tencentDnspod) verify(ctx context.Context) error {
	_, err := t.client.DescribeDomainListWithContext(ctx,
		&dnspod.DescribeDomainListRequest{Limit: common.Int64Ptr(1)})
	return tcErr(err)
}

// resolveZone 分页拉取账号下域名，按最长后缀匹配出根域名
func (t *tencentDnspod) resolveZone(ctx context.Context, name string) (string, error) {
	name = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), `.`)
	const limit = int64(100)
	var best string
	for offset := int64(0); offset <= 1000; offset += limit {
		resp, err := t.client.DescribeDomainListWithContext(ctx, &dnspod.DescribeDomainListRequest{
			Offset: common.Int64Ptr(offset),
			Limit:  common.Int64Ptr(limit),
		})
		if err != nil {
			return ``, tcErr(err)
		}
		for _, item := range resp.Response.DomainList {
			if item.Name == nil {
				continue
			}
			zone := strings.TrimSuffix(strings.ToLower(*item.Name), `.`)
			if strings.Compare(zone, ``) != 0 && (strings.Compare(name, zone) == 0 || strings.HasSuffix(name, `.`+zone)) {
				if len(zone) > len(best) {
					best = zone
				}
			}
		}
		// 已命中或不足一页（无更多数据）时停止翻页
		if strings.Compare(best, ``) != 0 || len(resp.Response.DomainList) < int(limit) {
			break
		}
	}
	if strings.Compare(best, ``) == 0 {
		return ``, fmt.Errorf(`腾讯云 DNSPod 账号下未找到 %s 对应的域名`, name)
	}
	return best, nil
}

// findRecord 查询同主机记录下值匹配的 TXT 记录 ID（不存在返回 0）
func (t *tencentDnspod) findRecord(ctx context.Context, domain, rr, value string) (uint64, error) {
	resp, err := t.client.DescribeRecordListWithContext(ctx, &dnspod.DescribeRecordListRequest{
		Domain:     common.StringPtr(domain),
		Subdomain:  common.StringPtr(rr),
		RecordType: common.StringPtr(`TXT`),
	})
	if err != nil {
		if tcNotFound(err) {
			return 0, nil // 该主机记录下无 TXT 记录
		}
		return 0, tcErr(err)
	}
	for _, item := range resp.Response.RecordList {
		if item.RecordId == nil || item.Value == nil {
			continue
		}
		if strings.Compare(normalizeTXTValue(*item.Value), normalizeTXTValue(value)) == 0 {
			return *item.RecordId, nil
		}
	}
	return 0, nil
}

// CreateTXT 新增 TXT 记录（已存在同值记录时幂等返回）
func (t *tencentDnspod) CreateTXT(ctx context.Context, record Record) (string, error) {
	domain, err := t.resolveZone(ctx, record.Name)
	if err != nil {
		return ``, err
	}
	rr := splitRecordName(record.Name, domain)
	if id, err := t.findRecord(ctx, domain, rr, record.Value); err != nil {
		return ``, err
	} else if id != 0 {
		return fmt.Sprintf(`%d`, id), nil
	}
	resp, err := t.client.CreateRecordWithContext(ctx, &dnspod.CreateRecordRequest{
		Domain:     common.StringPtr(domain),
		SubDomain:  common.StringPtr(rr),
		RecordType: common.StringPtr(`TXT`),
		RecordLine: common.StringPtr(`默认`),
		Value:      common.StringPtr(record.Value),
		TTL:        common.Uint64Ptr(600),
	})
	if err != nil {
		return ``, tcErr(err)
	}
	if resp.Response.RecordId == nil {
		return ``, fmt.Errorf(`腾讯云 DNSPod 创建记录未返回记录 ID`)
	}
	return fmt.Sprintf(`%d`, *resp.Response.RecordId), nil
}

// DeleteTXT 删除 TXT 记录（记录不存在时视为成功）
func (t *tencentDnspod) DeleteTXT(ctx context.Context, record Record) error {
	domain, err := t.resolveZone(ctx, record.Name)
	if err != nil {
		return err
	}
	id := record.ID
	if strings.Compare(id, ``) == 0 {
		rr := splitRecordName(record.Name, domain)
		found, err := t.findRecord(ctx, domain, rr, record.Value)
		if err != nil {
			return err
		}
		if found == 0 {
			return nil
		}
		id = fmt.Sprintf(`%d`, found)
	}
	var recordID uint64
	if _, err := fmt.Sscanf(id, `%d`, &recordID); err != nil {
		return fmt.Errorf(`腾讯云 DNSPod 记录 ID 不合法: %s`, id)
	}
	_, err = t.client.DeleteRecordWithContext(ctx, &dnspod.DeleteRecordRequest{
		Domain:   common.StringPtr(domain),
		RecordId: common.Uint64Ptr(recordID),
	})
	if err != nil && !tcNotFound(err) {
		return tcErr(err)
	}
	return nil
}
