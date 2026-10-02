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
	if strings.TrimSpace(cred.AccessKey) != `` && strings.TrimSpace(cred.AccessSecret) != `` {
		api, err := cloudflare.New(strings.TrimSpace(cred.AccessSecret), strings.TrimSpace(cred.AccessKey))
		if err != nil {
			return nil, fmt.Errorf(`初始化 Cloudflare SDK 失败: %w`, err)
		}
		return &cloudflareProvider{api: api}, nil
	}
	token := strings.TrimSpace(cred.APIToken)
	if token == `` {
		token = strings.TrimSpace(cred.AccessSecret)
	}
	if token != `` {
		api, err := cloudflare.NewWithAPIToken(token)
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
		if len(r.Result) > 0 && r.Result[0].ID != `` {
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
		if normalizeTXTValue(item.Content) == normalizeTXTValue(value) {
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
	} else if id != `` {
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
	if id == `` {
		if id, err = p.findRecord(ctx, zoneID, record.Name, record.Value); err != nil || id == `` {
			return err
		}
	}
	return p.api.DeleteDNSRecord(ctx, cloudflare.ZoneIdentifier(zoneID), id)
}

// 确保实现 Provider 接口（编译期校验）
var _ Provider = (*cloudflareProvider)(nil)
