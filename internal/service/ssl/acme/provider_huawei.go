// provider_huawei.go 华为云 DNS 适配器（官方 SDK）。
//
// 接入 huaweicloud-sdk-go-v3 的 DNS 服务（AK/SK 签名由 SDK 完成，不再手写），
// 公网 Zone 与记录集分两级管理：先按域名后缀匹配 Zone，再操作 TXT 记录集。
package acme

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/huaweicloud/huaweicloud-sdk-go-v3/core/auth/basic"
	sdkconfig "github.com/huaweicloud/huaweicloud-sdk-go-v3/core/config"
	dns "github.com/huaweicloud/huaweicloud-sdk-go-v3/services/dns/v2"
	"github.com/huaweicloud/huaweicloud-sdk-go-v3/services/dns/v2/model"
	dnsregion "github.com/huaweicloud/huaweicloud-sdk-go-v3/services/dns/v2/region"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"
)

// huaweiDefaultRegion 公网 DNS 常用默认地域（账号可另行指定）
const huaweiDefaultRegion = `cn-north-4`

// huaweiProvider 华为云 DNS 适配器
type huaweiProvider struct {
	client *dns.DnsClient // 官方 SDK 客户端
}

// newHuaweiProvider 由 AK/SK + 地域构建 SDK 客户端
func newHuaweiProvider(cred *Credentials) (*huaweiProvider, error) {
	regionID := strings.TrimSpace(cred.Region)
	if strings.Compare(regionID, ``) == 0 {
		regionID = huaweiDefaultRegion
	}
	region, err := dnsregion.SafeValueOf(regionID)
	if err != nil {
		return nil, fmt.Errorf(`华为云 DNS 地域 %q 不受支持: %w`, regionID, err)
	}
	auth, err := basic.NewCredentialsBuilder().WithAk(cred.AccessKey).WithSk(cred.AccessSecret).SafeBuild()
	if err != nil {
		return nil, fmt.Errorf(`华为云 DNS 凭据构建失败: %w`, err)
	}
	hcClient, err := dns.DnsClientBuilder().
		WithRegion(region).WithCredential(auth).
		WithHttpConfig(huaweiHttpConfig()).
		SafeBuild()
	if err != nil {
		return nil, fmt.Errorf(`华为云 DNS 客户端构建失败: %w`, err)
	}
	return &huaweiProvider{client: dns.NewDnsClient(hcClient)}, nil
}

// huaweiHttpConfig 面板配置了「代理地址」时注入 SDK 的 HTTP 代理
// （客户端按次构建，读取即时生效）；未配置返回 nil（builder 用默认配置）。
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
	if strings.Compare(u.Scheme, `https`) == 0 {
		return 443
	}
	return 80
}

// verify 连通性校验：查询账号下的公网 Zone 列表（只读）
func (p *huaweiProvider) verify(ctx context.Context) error {
	_ = ctx // ctx 由 verifier 接口约定提供，不发起带超时的调用
	_, err := p.client.ListPublicZones(&model.ListPublicZonesRequest{Limit: hI32(1)})
	return hErr(err)
}

// resolveZone 拉取账号下的公网 Zone，按域名后缀最长匹配
func (p *huaweiProvider) resolveZone(name string) (string, error) {
	resp, err := p.client.ListPublicZones(&model.ListPublicZonesRequest{Limit: hI32(500)})
	if err != nil {
		return ``, hErr(err)
	}
	lower := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), `.`)
	bestID, bestName := ``, ``
	if resp.Zones != nil {
		for _, zone := range *resp.Zones {
			if zone.Id == nil || zone.Name == nil {
				continue
			}
			zoneName := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(*zone.Name)), `.`)
			if strings.Compare(zoneName, ``) == 0 {
				continue
			}
			if strings.Compare(lower, zoneName) == 0 || strings.HasSuffix(lower, `.`+zoneName) {
				if len(zoneName) > len(bestName) {
					bestName, bestID = zoneName, *zone.Id
				}
			}
		}
	}
	if strings.Compare(bestID, ``) == 0 {
		return ``, fmt.Errorf(`华为云账号下未找到 %s 对应的域名`, name)
	}
	return bestID, nil
}

// findRecord 查询同主机记录下值匹配的 TXT 记录集标识（不存在返回空）
func (p *huaweiProvider) findRecord(zoneID, name, value string) (string, error) {
	resp, err := p.client.ListRecordSetsByZone(&model.ListRecordSetsByZoneRequest{
		ZoneId: zoneID,
		Type:   hStr(`TXT`),
		Limit:  hI32(500),
	})
	if err != nil {
		return ``, hErr(err)
	}
	if resp.Recordsets == nil {
		return ``, nil
	}
	for _, item := range *resp.Recordsets {
		if item.Id == nil || item.Name == nil {
			continue
		}
		if strings.Compare(strings.TrimSuffix(strings.ToLower(*item.Name), `.`), strings.TrimSuffix(strings.ToLower(name), `.`)) != 0 {
			continue
		}
		if item.Records != nil {
			for _, v := range *item.Records {
				if strings.Compare(normalizeTXTValue(v), normalizeTXTValue(value)) == 0 {
					return *item.Id, nil
				}
			}
		}
	}
	return ``, nil
}

// CreateTXT 新增 TXT 记录集（已存在同值记录时幂等返回）
func (p *huaweiProvider) CreateTXT(ctx context.Context, record Record) (string, error) {
	zoneID, err := p.resolveZone(record.Name)
	if err != nil {
		return ``, err
	}
	if id, err := p.findRecord(zoneID, record.Name, record.Value); err != nil {
		return ``, err
	} else if strings.Compare(id, ``) != 0 {
		return id, nil
	}
	fqdn := strings.TrimSuffix(record.Name, `.`) + `.`
	resp, err := p.client.CreateRecordSet(&model.CreateRecordSetRequest{
		ZoneId: zoneID,
		Body: &model.CreateRecordSetRequestBody{
			Name:    fqdn,
			Type:    `TXT`,
			Ttl:     hI32(300),
			Records: []string{record.Value},
		},
	})
	if err != nil {
		return ``, hErr(err)
	}
	if resp.Id == nil {
		return ``, fmt.Errorf(`华为云 DNS 创建记录集未返回记录 ID`)
	}
	return *resp.Id, nil
}

// DeleteTXT 删除 TXT 记录集（记录不存在时不应报错）
func (p *huaweiProvider) DeleteTXT(ctx context.Context, record Record) error {
	zoneID, err := p.resolveZone(record.Name)
	if err != nil {
		return err
	}
	id := record.ID
	if strings.Compare(id, ``) == 0 {
		if id, err = p.findRecord(zoneID, record.Name, record.Value); err != nil || strings.Compare(id, ``) == 0 {
			return err
		}
	}
	_, err = p.client.DeleteRecordSet(&model.DeleteRecordSetRequest{
		ZoneId:      zoneID,
		RecordsetId: id,
	})
	if err != nil && strings.Contains(err.Error(), `404`) {
		return nil // 记录已被外部删除
	}
	return hErr(err)
}

// hErr 华为云 SDK 错误统一转译
func hErr(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf(`华为云 DNS 接口失败: %w`, err)
}

// hI32 / hStr 华为 SDK 请求字段的指针辅助
func hI32(v int32) *int32   { return &v }
func hStr(v string) *string { return &v }

// 确保实现 Provider 接口（编译期校验）
var _ Provider = (*huaweiProvider)(nil)

// ListDomains 账号下公网 Zone 列表（单次最多 500）
func (p *huaweiProvider) ListDomains(ctx context.Context) ([]string, error) {
	resp, err := p.client.ListPublicZones(&model.ListPublicZonesRequest{Limit: hI32(500)})
	if err != nil {
		return nil, hErr(err)
	}
	out := []string{}
	if resp.Zones == nil {
		return out, nil
	}
	for _, zone := range *resp.Zones {
		if zone.Name == nil {
			continue
		}
		if name := strings.TrimSuffix(strings.ToLower(*zone.Name), `.`); strings.Compare(name, ``) != 0 {
			out = append(out, name)
		}
	}
	return out, nil
}

// ListRecords Zone 下记录集（全类型；记录集可能含多值，逐值展开一条记录）
func (p *huaweiProvider) ListRecords(
	ctx context.Context, domain, hostKeyword string,
) ([]DomainRecord, error) {
	zoneID, err := p.resolveZone(domain)
	if err != nil {
		return nil, err
	}
	zone := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(domain)), `.`)
	resp, err := p.client.ListRecordSetsByZone(&model.ListRecordSetsByZoneRequest{
		ZoneId: zoneID,
		Limit:  hI32(500),
	})
	if err != nil {
		return nil, hErr(err)
	}
	out := []DomainRecord{}
	if resp.Recordsets == nil {
		return out, nil
	}
	for _, item := range *resp.Recordsets {
		if item.Id == nil || item.Name == nil || item.Type == nil {
			continue
		}
		rr := stripZoneSuffix(*item.Name, domain)
		if !rrMatches(rr, hostKeyword) {
			continue
		}
		values := []string{``}
		if item.Records != nil {
			values = *item.Records
		}
		for _, v := range values {
			ttl := 0
			if item.Ttl != nil {
				ttl = int(*item.Ttl)
			}
			out = append(out, DomainRecord{
				ID: *item.Id, Domain: zone, Host: rr, Type: *item.Type,
				Value: v, TTL: ttl, Status: rrStatus(hStrVal(item.Status)),
			})
		}
	}
	return out, nil
}

// hStrVal 华为 SDK 响应字符串字段取值（nil 安全）
func hStrVal(v *string) string {
	if v == nil {
		return ``
	}
	return *v
}

// 确保实现 RecordSource 接口（编译期校验）
var _ RecordSource = (*huaweiProvider)(nil)
