// provider_aliyun.go 阿里云 DNS（云解析 DNS）适配器（官方 SDK）。
//
// 接入 alibabacloud-go/alidns-20150109（RPC 签名由 SDK 完成，不再手写），
// 覆盖域名列表查询、解析记录增删与连通性校验。
package acme

import (
	"context"
	"errors"
	"fmt"
	"strings"

	alidns "github.com/alibabacloud-go/alidns-20150109/v5/client"
	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	"github.com/alibabacloud-go/tea/tea"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"
)

// aliyunProvider 阿里云 DNS 适配器
type aliyunProvider struct {
	client *alidns.Client // 官方 SDK 客户端
}

// newAliyunProvider 由 AccessKey/Secret 构建 SDK 客户端
func newAliyunProvider(cred *Credentials) (*aliyunProvider, error) {
	cfg := &openapi.Config{
		AccessKeyId:     tea.String(cred.AccessKey),
		AccessKeySecret: tea.String(cred.AccessSecret),
		Endpoint:        tea.String(`alidns.aliyuncs.com`),
	}
	applyAliyunProxy(cfg)
	client, err := alidns.NewClient(cfg)
	if err != nil {
		return nil, fmt.Errorf(`初始化阿里云 DNS SDK 失败: %w`, err)
	}
	return &aliyunProvider{client: client}, nil
}

// applyAliyunProxy 面板配置了「代理地址」时注入 SDK 的 HttpProxy/HttpsProxy
// （客户端按次构建，读取即时生效）。
func applyAliyunProxy(cfg *openapi.Config) {
	if proxy := httpx.CurrentProxyURL(); strings.Compare(proxy, ``) != 0 {
		cfg.HttpProxy, cfg.HttpsProxy = tea.String(proxy), tea.String(proxy)
	}
}

// aliErr 阿里云 SDK 错误统一转译（保留厂商原始错误码便于定位）
func aliErr(err error) error {
	var sdkErr *tea.SDKError
	if errors.As(err, &sdkErr) {
		return fmt.Errorf(`阿里云 DNS 接口失败: %s (%s)`,
			tea.StringValue(sdkErr.Message), tea.StringValue(sdkErr.Code))
	}
	return err
}

// verify 连通性校验：列出账号下的域名（只读，签名通过即凭据有效）
func (p *aliyunProvider) verify(ctx context.Context) error {
	_ = ctx // ctx 由 verifier 接口约定提供，不发起带超时的调用
	_, err := p.client.DescribeDomains(
		(&alidns.DescribeDomainsRequest{}).SetPageSize(1))
	return aliErr(err)
}

// resolveZone 分页拉取账号下域名，按最长后缀匹配出根域名
func (p *aliyunProvider) resolveZone(name string) (string, error) {
	name = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), `.`)
	const pageSize = int64(100)
	var best string
	for page := int64(1); page <= 20; page++ {
		resp, err := p.client.DescribeDomains(
			(&alidns.DescribeDomainsRequest{}).SetPageNumber(page).SetPageSize(pageSize))
		if err != nil {
			return ``, aliErr(err)
		}
		if resp.Body == nil || resp.Body.Domains == nil {
			break
		}
		for _, item := range resp.Body.Domains.Domain {
			zone := strings.TrimSuffix(strings.ToLower(tea.StringValue(item.DomainName)), `.`)
			if strings.Compare(zone, ``) != 0 && (strings.Compare(name, zone) == 0 || strings.HasSuffix(name, `.`+zone)) {
				if len(zone) > len(best) {
					best = zone
				}
			}
		}
		// 已命中或不足一页（无更多数据）时停止翻页
		if strings.Compare(best, ``) != 0 || len(resp.Body.Domains.Domain) < int(pageSize) {
			break
		}
	}
	if strings.Compare(best, ``) == 0 {
		return ``, fmt.Errorf(`阿里云账号下未找到 %s 对应的域名`, name)
	}
	return best, nil
}

// findRecord 查询同主机记录下值匹配的 TXT 记录标识（不存在返回空）
func (p *aliyunProvider) findRecord(domain, rr, value string) (string, error) {
	resp, err := p.client.DescribeDomainRecords(
		(&alidns.DescribeDomainRecordsRequest{}).
			SetDomainName(domain).SetRRKeyWord(rr).SetType(`TXT`).SetPageSize(100))
	if err != nil {
		return ``, aliErr(err)
	}
	if resp.Body == nil || resp.Body.DomainRecords == nil {
		return ``, nil
	}
	for _, item := range resp.Body.DomainRecords.Record {
		if strings.Compare(tea.StringValue(item.RR), rr) == 0 &&
			strings.Compare(normalizeTXTValue(tea.StringValue(item.Value)), normalizeTXTValue(value)) == 0 {
			return tea.StringValue(item.RecordId), nil
		}
	}
	return ``, nil
}

// CreateTXT 新增 TXT 记录（已存在同值记录时幂等返回）
func (p *aliyunProvider) CreateTXT(ctx context.Context, record Record) (string, error) {
	domain, err := p.resolveZone(record.Name)
	if err != nil {
		return ``, err
	}
	rr := splitRecordName(record.Name, domain)
	if id, err := p.findRecord(domain, rr, record.Value); err != nil {
		return ``, err
	} else if strings.Compare(id, ``) != 0 {
		return id, nil
	}
	resp, err := p.client.AddDomainRecord(
		(&alidns.AddDomainRecordRequest{}).
			SetDomainName(domain).SetRR(rr).SetType(`TXT`).
			SetValue(record.Value).SetTTL(600))
	if err != nil {
		return ``, aliErr(err)
	}
	if resp.Body == nil || strings.Compare(tea.StringValue(resp.Body.RecordId), ``) == 0 {
		return ``, fmt.Errorf(`阿里云 DNS 创建记录未返回记录 ID`)
	}
	return tea.StringValue(resp.Body.RecordId), nil
}

// DeleteTXT 删除 TXT 记录（记录不存在时不应报错）
func (p *aliyunProvider) DeleteTXT(ctx context.Context, record Record) error {
	domain, err := p.resolveZone(record.Name)
	if err != nil {
		return err
	}
	id := record.ID
	if strings.Compare(id, ``) == 0 {
		rr := splitRecordName(record.Name, domain)
		if id, err = p.findRecord(domain, rr, record.Value); err != nil || strings.Compare(id, ``) == 0 {
			return err
		}
	}
	_, err = p.client.DeleteDomainRecord(
		(&alidns.DeleteDomainRecordRequest{}).SetRecordId(id))
	return aliErr(err)
}

// 确保实现 Provider 接口（编译期校验）
var _ Provider = (*aliyunProvider)(nil)

// ListDomains 账号下域名列表（分页聚合，最多 20 页）
func (p *aliyunProvider) ListDomains(ctx context.Context) ([]string, error) {
	const pageSize = int64(100)
	out := []string{}
	for page := int64(1); page <= 20; page++ {
		resp, err := p.client.DescribeDomains(
			(&alidns.DescribeDomainsRequest{}).SetPageNumber(page).SetPageSize(pageSize))
		if err != nil {
			return nil, aliErr(err)
		}
		if resp.Body == nil || resp.Body.Domains == nil {
			break
		}
		for _, item := range resp.Body.Domains.Domain {
			if zone := strings.TrimSuffix(strings.ToLower(tea.StringValue(item.DomainName)), `.`); strings.Compare(zone, ``) != 0 {
				out = append(out, zone)
			}
		}
		if len(resp.Body.Domains.Domain) < int(pageSize) {
			break
		}
	}
	return out, nil
}

// ListRecords 域名下解析记录（全类型，内存按主机记录模糊过滤；最多 50 页）
func (p *aliyunProvider) ListRecords(
	ctx context.Context, domain, hostKeyword string,
) ([]DomainRecord, error) {
	zone := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(domain)), `.`)
	out := []DomainRecord{}
	for page := int64(1); page <= 50; page++ {
		resp, err := p.client.DescribeDomainRecords(
			(&alidns.DescribeDomainRecordsRequest{}).
				SetDomainName(domain).SetPageNumber(page).SetPageSize(100))
		if err != nil {
			return nil, aliErr(err)
		}
		if resp.Body == nil || resp.Body.DomainRecords == nil {
			break
		}
		for _, item := range resp.Body.DomainRecords.Record {
			rr := tea.StringValue(item.RR)
			if !rrMatches(rr, hostKeyword) {
				continue
			}
			out = append(out, DomainRecord{
				ID:     tea.StringValue(item.RecordId),
				Domain: zone,
				Host:   rr,
				Type:   tea.StringValue(item.Type),
				Value:  tea.StringValue(item.Value),
				TTL:    int(tea.Int64Value(item.TTL)),
				Status: rrStatus(tea.StringValue(item.Status)),
			})
		}
		if len(resp.Body.DomainRecords.Record) < 100 {
			break
		}
	}
	return out, nil
}

// 确保实现 RecordSource 接口（编译期校验）
var _ RecordSource = (*aliyunProvider)(nil)
