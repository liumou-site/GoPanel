// provider_cloudflare.go Cloudflare DNS 适配器（官方 SDK）。
//
// 接入 cloudflare-go：API Token（Bearer）与 Global API Key（邮箱 + Key）
// 两种认证形态；按名称自动定位 Zone，再创建 / 删除 TXT 记录。
package acme

import (
	"context"
	"fmt"
	"strings"

	"github.com/cloudflare/cloudflare-go"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"
)

// cloudflareProvider Cloudflare 适配器
type cloudflareProvider struct {
	api *cloudflare.API // 官方 SDK 客户端
}

// newCloudflareProvider 按凭据形态构建客户端。
//
//   - AccessKey + AccessSecret → Global API Key 模式（AccessKey 为邮箱）；
//   - 否则 → API Token（Bearer）模式：APIToken 优先，AccessSecret 兜底。
func newCloudflareProvider(cred *Credentials) (*cloudflareProvider, error) {
	// 面板配置了「代理地址」时注入代理感知 client（api.cloudflare.com 境外可达性）
	client := httpx.Client(httpTimeout)
	if strings.Compare(strings.TrimSpace(cred.AccessKey), ``) != 0 && strings.Compare(strings.TrimSpace(cred.AccessSecret), ``) != 0 {
		api, err := cloudflare.New(strings.TrimSpace(cred.AccessSecret), strings.TrimSpace(cred.AccessKey),
			cloudflare.HTTPClient(client))
		if err != nil {
			return nil, fmt.Errorf(`初始化 Cloudflare SDK 失败: %w`, err)
		}
		return &cloudflareProvider{api: api}, nil
	}
	token := strings.TrimSpace(cred.APIToken)
	if strings.Compare(token, ``) == 0 {
		token = strings.TrimSpace(cred.AccessSecret)
	}
	if strings.Compare(token, ``) != 0 {
		api, err := cloudflare.NewWithAPIToken(token, cloudflare.HTTPClient(client))
		if err != nil {
			return nil, fmt.Errorf(`初始化 Cloudflare SDK 失败: %w`, err)
		}
		return &cloudflareProvider{api: api}, nil
	}
	return nil, fmt.Errorf(`%w: Cloudflare 凭据缺失（需要 API Token 或 Global API Key）`, ErrProviderUnsupported)
}

// verify 连通性校验：查询账号下的 Zone 列表（只读）
func (p *cloudflareProvider) verify(ctx context.Context) error {
	_, err := p.api.ListZonesContext(ctx, cloudflare.WithZoneFilters(``, ``, ``))
	return err
}

// resolveZone 按候选根域名查询 Zone（精确名称过滤，逐个尝试）
func (p *cloudflareProvider) resolveZone(ctx context.Context, name string) (string, error) {
	for _, candidate := range parentZoneCandidates(name) {
		r, err := p.api.ListZonesContext(ctx, cloudflare.WithZoneFilters(candidate, ``, ``))
		if err != nil {
			return ``, err
		}
		if len(r.Result) > 0 && strings.Compare(r.Result[0].ID, ``) != 0 {
			return r.Result[0].ID, nil
		}
	}
	return ``, fmt.Errorf(`cloudflare 账号下未找到 %s 对应的域名`, name)
}

// findRecord 查询同值 TXT 记录
func (p *cloudflareProvider) findRecord(ctx context.Context, zoneID, name, value string) (string, error) {
	records, _, err := p.api.ListDNSRecords(ctx, cloudflare.ZoneIdentifier(zoneID),
		cloudflare.ListDNSRecordsParams{Type: `TXT`, Name: name})
	if err != nil {
		return ``, err
	}
	for _, item := range records {
		if strings.Compare(normalizeTXTValue(item.Content), normalizeTXTValue(value)) == 0 {
			return item.ID, nil
		}
	}
	return ``, nil
}

// CreateTXT 新增 TXT 记录
func (p *cloudflareProvider) CreateTXT(ctx context.Context, record Record) (string, error) {
	zoneID, err := p.resolveZone(ctx, record.Name)
	if err != nil {
		return ``, err
	}
	if id, err := p.findRecord(ctx, zoneID, record.Name, record.Value); err != nil {
		return ``, err
	} else if strings.Compare(id, ``) != 0 {
		return id, nil
	}
	resp, err := p.api.CreateDNSRecord(ctx, cloudflare.ZoneIdentifier(zoneID),
		cloudflare.CreateDNSRecordParams{
			Type:    `TXT`,
			Name:    record.Name,
			Content: record.Value,
			TTL:     60,
		})
	if err != nil {
		return ``, err
	}
	return resp.ID, nil
}

// DeleteTXT 删除 TXT 记录
func (p *cloudflareProvider) DeleteTXT(ctx context.Context, record Record) error {
	zoneID, err := p.resolveZone(ctx, record.Name)
	if err != nil {
		return err
	}
	id := record.ID
	if strings.Compare(id, ``) == 0 {
		if id, err = p.findRecord(ctx, zoneID, record.Name, record.Value); err != nil || strings.Compare(id, ``) == 0 {
			return err
		}
	}
	return p.api.DeleteDNSRecord(ctx, cloudflare.ZoneIdentifier(zoneID), id)
}

// 确保实现 Provider 接口（编译期校验）
var _ Provider = (*cloudflareProvider)(nil)

// ListDomains 账号下 Zone 列表（分页聚合，最多 20 页）
func (p *cloudflareProvider) ListDomains(ctx context.Context) ([]string, error) {
	out := []string{}
	for page := 1; page <= 20; page++ {
		r, err := p.api.ListZonesContext(ctx,
			cloudflare.WithZoneFilters(``, ``, ``),
			cloudflare.WithPagination(cloudflare.PaginationOptions{Page: page, PerPage: 50}))
		if err != nil {
			return nil, err
		}
		for _, zone := range r.Result {
			if name := strings.TrimSuffix(strings.ToLower(zone.Name), `.`); strings.Compare(name, ``) != 0 {
				out = append(out, name)
			}
		}
		if len(r.Result) < 50 {
			break
		}
	}
	return out, nil
}

// ListRecords Zone 下解析记录（全类型，内存按主机记录模糊过滤；最多 20 页）
func (p *cloudflareProvider) ListRecords(
	ctx context.Context, domain, hostKeyword string,
) ([]DomainRecord, error) {
	zoneID, err := p.resolveZone(ctx, domain)
	if err != nil {
		return nil, err
	}
	zone := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(domain)), `.`)
	out := []DomainRecord{}
	for page := 1; page <= 20; page++ {
		params := cloudflare.ListDNSRecordsParams{}
		params.PerPage = 100
		params.Page = page
		records, _, err := p.api.ListDNSRecords(ctx, cloudflare.ZoneIdentifier(zoneID), params)
		if err != nil {
			return nil, err
		}
		for _, item := range records {
			rr := stripZoneSuffix(item.Name, domain)
			if !rrMatches(rr, hostKeyword) {
				continue
			}
			out = append(out, DomainRecord{
				ID: item.ID, Domain: zone, Host: rr, Type: item.Type,
				Value: item.Content, TTL: item.TTL,
			})
		}
		if len(records) < 100 {
			break
		}
	}
	return out, nil
}

// 确保实现 RecordSource 接口（编译期校验）
var _ RecordSource = (*cloudflareProvider)(nil)
