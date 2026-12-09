// provider_namesilo.go NameSilo DNS 适配器。
//
// NameSilo 未提供官方 Go SDK，保留对官方 REST API 的最小实现：
// 单一 API Key（无 AK/SK 概念），接口为 /api/dnsAddRecord 与
// /api/dnsDeleteRecord，以 XML 返回结果。
package acme

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

const namesiloAPI = `https://api.namesilo.com/api`

// namesiloProvider NameSilo 适配器
type namesiloProvider struct {
	cred *Credentials // DNS 账号凭据
}

// namesiloResponse NameSilo 统一响应
type namesiloResponse struct {
	XMLName xml.Name `xml:"namesilo"` // XML 根元素（解码定位用）
	Reply   struct {
		Code   string `xml:"code"`   // 状态码（300 为成功）
		Detail string `xml:"detail"` // 状态描述
		Record struct {
			ID string `xml:"record_id"` // 新建记录的 ID
		} `xml:"record"` // 创建记录时返回的单条记录
		ResourceRecord []struct {
			RecordID string `xml:"record_id"` // 记录 ID
			Type     string `xml:"type"`      // 记录类型
			Host     string `xml:"host"`      // 主机记录
			Value    string `xml:"value"`     // 记录值
			TTL      int    `xml:"ttl"`       // TTL（秒）
		} `xml:"resource_record"` // 记录列表（查询时返回）
		Domains struct {
			Domain []string `xml:"domain"` // 域名列表（listDomains 时返回）
		} `xml:"domains"` // 域名集合
	} `xml:"reply"` // 响应主体
}

// CreateTXT 新增 TXT 记录
func (p *namesiloProvider) CreateTXT(ctx context.Context, record Record) (string, error) {
	domain, err := p.resolveZone(ctx, record.Name)
	if err != nil {
		return ``, err
	}
	rr := splitRecordName(record.Name, domain)
	if id, err := p.findRecord(ctx, domain, rr, record.Value); err != nil {
		return ``, err
	} else if strings.Compare(id, ``) != 0 {
		return id, nil
	}
	resp, err := p.call(ctx, `dnsAddRecord`, map[string]string{
		`domain`:  domain,
		`rrtype`:  `TXT`,
		`rrhost`:  rr,
		`rrvalue`: record.Value,
		`rrttl`:   `3600`,
	})
	if err != nil {
		return ``, err
	}
	return resp.Reply.Record.ID, nil
}

// DeleteTXT 删除 TXT 记录
func (p *namesiloProvider) DeleteTXT(ctx context.Context, record Record) error {
	domain, err := p.resolveZone(ctx, record.Name)
	if err != nil {
		return err
	}
	id := record.ID
	if strings.Compare(id, ``) == 0 {
		rr := splitRecordName(record.Name, domain)
		if id, err = p.findRecord(ctx, domain, rr, record.Value); err != nil || strings.Compare(id, ``) == 0 {
			return err
		}
	}
	params := map[string]string{`domain`: domain}
	if strings.Compare(id, `@`) == 0 {
		// NameSilo 的 dnsDeleteRecord 要求 rrid，无 ID 时按主机记录回退
		rr := splitRecordName(record.Name, domain)
		params[`rrhost`] = rr
	} else {
		params[`rrid`] = id
	}
	_, err = p.call(ctx, `dnsDeleteRecord`, params)
	return err
}

// resolveZone 由记录名推导根域名。
//
// NameSilo 未提供「按域名后缀查 Zone」的接口，且 /listDomains 的响应不含记录结构，
// 因此按候选根域名从长到短逐个调用 dnsListRecords：接口返回成功即认为该域名在账号下。
func (p *namesiloProvider) resolveZone(ctx context.Context, name string) (string, error) {
	lower := strings.ToLower(strings.TrimSuffix(name, `.`))
	for _, candidate := range parentZoneCandidates(name) {
		if !strings.HasSuffix(lower, candidate) {
			continue
		}
		if _, err := p.call(ctx, `dnsListRecords`, map[string]string{`domain`: candidate}); err == nil {
			return candidate, nil
		}
	}
	return ``, fmt.Errorf(`NameSilo 账号下未找到 %s 对应的域名`, name)
}

// findRecord 查询同值 TXT 记录
func (p *namesiloProvider) findRecord(ctx context.Context, domain, rr, value string) (string, error) {
	resp, err := p.call(ctx, `dnsListRecords`, map[string]string{`domain`: domain})
	if err != nil {
		return ``, err
	}
	for _, item := range resp.Reply.ResourceRecord {
		if !strings.EqualFold(item.Type, `TXT`) || !strings.EqualFold(item.Host, rr) {
			continue
		}
		if strings.Compare(normalizeTXTValue(item.Value), normalizeTXTValue(value)) == 0 {
			return item.RecordID, nil
		}
	}
	return ``, nil
}

// verify 连通性校验：查询账号下的域名列表（只读）
func (p *namesiloProvider) verify(ctx context.Context) error {
	_, err := p.call(ctx, `listDomains`, nil)
	return err
}

// call 执行 NameSilo 请求
func (p *namesiloProvider) call(ctx context.Context, action string, params map[string]string) (*namesiloResponse, error) {
	token := p.cred.APIToken
	if strings.Compare(token, ``) == 0 {
		token = p.cred.AccessSecret
	}
	query := url.Values{}
	for k, v := range params {
		query.Set(k, v)
	}
	query.Set(`version`, `1`)
	query.Set(`type`, `xml`)
	query.Set(`key`, token)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		namesiloAPI+`/`+action+`?`+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(`User-Agent`, userAgent())
	body, status, err := doRequest(req)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, statusError(`NameSilo`, status, body)
	}
	resp := &namesiloResponse{}
	if err := xml.Unmarshal(body, resp); err != nil {
		return nil, fmt.Errorf(`解析 NameSilo 响应失败: %w`, err)
	}
	// 300 为成功，301/302 表示记录不存在等可容忍情况
	if code := resp.Reply.Code; strings.Compare(code, `300`) != 0 {
		return nil, fmt.Errorf(`NameSilo 接口失败: %s (%s)`, resp.Reply.Detail, code)
	}
	return resp, nil
}

// 确保实现 Provider 接口
var _ Provider = (*namesiloProvider)(nil)

// ListDomains 账号下域名列表
func (p *namesiloProvider) ListDomains(ctx context.Context) ([]string, error) {
	resp, err := p.call(ctx, `listDomains`, nil)
	if err != nil {
		return nil, err
	}
	out := []string{}
	out = append(out, resp.Reply.Domains.Domain...)
	return out, nil
}

// ListRecords 域名下解析记录（内存按主机记录模糊过滤）
func (p *namesiloProvider) ListRecords(
	ctx context.Context, domain, hostKeyword string,
) ([]DomainRecord, error) {
	resp, err := p.call(ctx, `dnsListRecords`, map[string]string{`domain`: domain})
	if err != nil {
		return nil, err
	}
	zone := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(domain)), `.`)
	out := []DomainRecord{}
	for _, item := range resp.Reply.ResourceRecord {
		if !rrMatches(item.Host, hostKeyword) {
			continue
		}
		out = append(out, DomainRecord{
			ID: item.RecordID, Domain: zone, Host: item.Host, Type: strings.ToUpper(item.Type),
			Value: item.Value, TTL: item.TTL,
		})
	}
	return out, nil
}

// 确保实现 RecordSource 接口（编译期校验）
var _ RecordSource = (*namesiloProvider)(nil)
