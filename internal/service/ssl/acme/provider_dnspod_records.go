// provider_dnspod_records.go DNSPod 解析记录只读查询（双通道分流）。
//
// 腾讯云 SecretId 通道走 API 3.0（provider_dnspod_tencent.go），
// 经典登录令牌通道走 dnsapi.cn（provider_dnspod_legacy.go）。
package acme

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	dnspod "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/dnspod/v20210323"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// ListDomains 账号下域名列表（按凭据类型分流）
func (p *dnspodProvider) ListDomains(ctx context.Context) ([]string, error) {
	if tc, err := p.tencent(); err != nil {
		return nil, err
	} else if tc != nil {
		return tc.ListDomains(ctx)
	}
	return p.legacyListDomains(ctx)
}

// ListRecords 域名下解析记录（按凭据类型分流；内存按主机记录模糊过滤）
func (p *dnspodProvider) ListRecords(
	ctx context.Context, domain, hostKeyword string,
) ([]DomainRecord, error) {
	if tc, err := p.tencent(); err != nil {
		return nil, err
	} else if tc != nil {
		return tc.ListRecords(ctx, domain, hostKeyword)
	}
	return p.legacyListRecords(ctx, domain, hostKeyword)
}

// ListDomains 腾讯云通道：分页拉取域名列表
func (t *tencentDnspod) ListDomains(ctx context.Context) ([]string, error) {
	const limit = int64(100)
	out := []string{}
	for offset := int64(0); offset <= 10000; offset += limit {
		resp, err := t.client.DescribeDomainListWithContext(ctx, &dnspod.DescribeDomainListRequest{
			Offset: common.Int64Ptr(offset),
			Limit:  common.Int64Ptr(limit),
		})
		if err != nil {
			return nil, tcErr(err)
		}
		for _, item := range resp.Response.DomainList {
			if item.Name == nil {
				continue
			}
			if zone := strings.TrimSuffix(strings.ToLower(*item.Name), `.`); strings.Compare(zone, ``) != 0 {
				out = append(out, zone)
			}
		}
		if len(resp.Response.DomainList) < int(limit) {
			break
		}
	}
	return out, nil
}

// ListRecords 腾讯云通道：域名下解析记录（全类型）
func (t *tencentDnspod) ListRecords(
	ctx context.Context, domain, hostKeyword string,
) ([]DomainRecord, error) {
	zone := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(domain)), `.`)
	out := []DomainRecord{}
	for offset := uint64(0); offset <= 10000; offset += 100 {
		resp, err := t.client.DescribeRecordListWithContext(ctx, &dnspod.DescribeRecordListRequest{
			Domain: common.StringPtr(domain),
			Offset: common.Uint64Ptr(offset),
			Limit:  common.Uint64Ptr(100),
		})
		if err != nil {
			if tcNotFound(err) {
				return out, nil
			}
			return nil, tcErr(err)
		}
		for _, item := range resp.Response.RecordList {
			if item.RecordId == nil || item.Name == nil || item.Type == nil || item.Value == nil {
				continue
			}
			if !rrMatches(*item.Name, hostKeyword) {
				continue
			}
			out = append(out, DomainRecord{
				ID:     fmt.Sprintf(`%d`, *item.RecordId),
				Domain: zone,
				Host:   *item.Name,
				Type:   *item.Type,
				Value:  *item.Value,
				TTL:    ttlOf(item.TTL),
				Status: rrStatus(strPtrVal(item.Status)),
			})
		}
		if len(resp.Response.RecordList) < 100 {
			break
		}
	}
	return out, nil
}

// legacyListDomains 经典通道：分页拉取域名列表
func (p *dnspodProvider) legacyListDomains(ctx context.Context) ([]string, error) {
	out := []string{}
	for offset := 0; offset <= 3000; offset += 100 {
		body, err := p.call(ctx, `Domain.List`, map[string]string{
			`type`: `all`, `offset`: fmt.Sprintf(`%d`, offset), `length`: `100`,
		})
		if err != nil {
			return nil, err
		}
		var raw struct {
			Status struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"status"`
			Domains []struct {
				Name string `json:"name"`
			} `json:"domains"`
		}
		if err := json.Unmarshal(body, &raw); err != nil {
			return nil, fmt.Errorf(`解析 DNSPod 域名列表失败: %w`, err)
		}
		if strings.Compare(raw.Status.Code, `1`) != 0 {
			return nil, fmt.Errorf(`DNSPod 查询域名失败: %s (%s)`, raw.Status.Message, raw.Status.Code)
		}
		for _, d := range raw.Domains {
			if zone := strings.TrimSuffix(strings.ToLower(d.Name), `.`); strings.Compare(zone, ``) != 0 {
				out = append(out, zone)
			}
		}
		if len(raw.Domains) < 100 {
			break
		}
	}
	return out, nil
}

// legacyListRecords 经典通道：域名下解析记录（全类型，分页聚合）
func (p *dnspodProvider) legacyListRecords(
	ctx context.Context, domain, hostKeyword string,
) ([]DomainRecord, error) {
	zone := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(domain)), `.`)
	out := []DomainRecord{}
	for offset := 0; offset <= 3000; offset += 100 {
		body, err := p.call(ctx, `Record.List`, map[string]string{
			`domain`: domain,
			`offset`: fmt.Sprintf(`%d`, offset),
			`length`: `100`,
		})
		if err != nil {
			return nil, err
		}
		resp, err := parseDNSPodResponse(body)
		if err != nil {
			return nil, err
		}
		for _, item := range resp.Records {
			if !rrMatches(item.Name, hostKeyword) {
				continue
			}
			ttl := 0
			if v, err := item.TTL.Int64(); err == nil {
				ttl = int(v)
			}
			out = append(out, DomainRecord{
				ID: item.Id.String(), Domain: zone, Host: item.Name, Type: item.Type,
				Value: item.Value, TTL: ttl, Status: rrStatus(item.Status),
			})
		}
		if len(resp.Records) < 100 {
			break
		}
	}
	return out, nil
}

// ttlOf 腾讯云 TTL 指针转 int（nil 安全）
func ttlOf(v *uint64) int {
	if v == nil {
		return 0
	}
	return util.ToIntFromUint64(uint64(*v))
}

// strPtrVal 腾讯云字符串指针取值（nil 安全）
func strPtrVal(v *string) string {
	if v == nil {
		return ``
	}
	return *v
}

// 确保实现 RecordSource 接口（编译期校验）
var _ RecordSource = (*dnspodProvider)(nil)
