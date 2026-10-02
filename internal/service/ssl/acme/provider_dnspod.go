// provider_dnspod.go DNSPod（腾讯云）适配器。
//
// 使用 DNSPod 开放 API（https://dnsapi.cn/...），认证方式为
// Header 中的「登录 Token：ID,Token」，覆盖记录创建与删除。
package acme

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

const dnspodAPI = `https://dnsapi.cn/`

// dnspodProvider DNSPod 适配器
type dnspodProvider struct {
	cred *Credentials // DNS 账号凭据
}

// dnspodResponse DNSPod 统一响应结构
type dnspodResponse struct {
	Status struct {
		Code    string `json:"code"`    // 状态码（1 为成功）
		Message string `json:"message"` // 状态描述
	} `json:"status"` // 业务状态（1 为成功）
	Record struct {
		Id    json.Number `json:"id"`    // 记录 ID
		Name  string      `json:"name"`  // 主机记录
		Value string      `json:"value"` // 记录值
	} `json:"record"` // 单条记录（创建时返回）
	Records []struct {
		Id    json.Number `json:"id"`    // 记录 ID
		Name  string      `json:"name"`  // 主机记录
		Value string      `json:"value"` // 记录值
	} `json:"records"` // 记录列表（查询时返回）
}

// CreateTXT 新增 TXT 记录
func (p *dnspodProvider) CreateTXT(ctx context.Context, record Record) (string, error) {
	domain, err := p.resolveZone(ctx, record.Name)
	if err != nil {
		return ``, err
	}
	rr, _ := splitRecordName(record.Name, domain)
	if id, err := p.findRecord(ctx, domain, rr, record.Value); err != nil {
		return ``, err
	} else if id != `` {
		return id, nil
	}
	body, err := p.call(ctx, `Record.Create`, map[string]string{
		`domain`:      domain,
		`sub_domain`:  rr,
		`record_type`: `TXT`,
		`record_line`: `默认`,
		`value`:       record.Value,
		`ttl`:         `600`,
	})
	if err != nil {
		return ``, err
	}
	resp, err := parseDNSPodResponse(body)
	if err != nil {
		return ``, err
	}
	return resp.Record.Id.String(), nil
}

// DeleteTXT 删除 TXT 记录
func (p *dnspodProvider) DeleteTXT(ctx context.Context, record Record) error {
	domain, err := p.resolveZone(ctx, record.Name)
	if err != nil {
		return err
	}
	id := record.ID
	if id == `` {
		rr, _ := splitRecordName(record.Name, domain)
		if id, err = p.findRecord(ctx, domain, rr, record.Value); err != nil || id == `` {
			return err
		}
	}
	body, err := p.call(ctx, `Record.Remove`, map[string]string{
		`domain`:    domain,
		`record_id`: id,
	})
	if err != nil {
		return err
	}
	_, err = parseDNSPodResponse(body)
	return err
}

// resolveZone 通过 Domain.List 找到最匹配的根域名
func (p *dnspodProvider) resolveZone(ctx context.Context, name string) (string, error) {
	body, err := p.call(ctx, `Domain.List`, map[string]string{`type`: `all`, `offset`: `0`, `length`: `100`})
	if err != nil {
		return ``, err
	}
	var raw struct {
		Status struct {
			Code    string `json:"code"`    // 状态码（1 为成功）
			Message string `json:"message"` // 状态描述
		} `json:"status"` // 业务状态
		Domains []struct {
			Name string `json:"name"` // 域名
		} `json:"domains"` // 账号下域名列表
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return ``, fmt.Errorf(`解析 DNSPod 域名列表失败: %w`, err)
	}
	if raw.Status.Code != `1` {
		return ``, fmt.Errorf(`DNSPod 查询域名失败: %s (%s)`, raw.Status.Message, raw.Status.Code)
	}
	lower := strings.ToLower(strings.TrimSuffix(name, `.`))
	best := ``
	for _, d := range raw.Domains {
		zone := strings.ToLower(strings.TrimSuffix(d.Name, `.`))
		if zone == `` {
			continue
		}
		if lower == zone || strings.HasSuffix(lower, `.`+zone) {
			if len(zone) > len(best) {
				best = zone
			}
		}
	}
	if best == `` {
		return ``, fmt.Errorf(`DNSPod 账号下未找到 %s 对应的域名`, name)
	}
	return best, nil
}

// findRecord 查询同主机记录下值匹配的 TXT 记录
func (p *dnspodProvider) findRecord(ctx context.Context, domain, rr, value string) (string, error) {
	body, err := p.call(ctx, `Record.List`, map[string]string{
		`domain`:      domain,
		`sub_domain`:  rr,
		`record_type`: `TXT`,
	})
	if err != nil {
		return ``, err
	}
	resp, err := parseDNSPodResponse(body)
	if err != nil {
		// 记录不存在时 DNSPod 返回错误码，此处视为无匹配
		return ``, nil
	}
	for _, item := range resp.Records {
		if strings.EqualFold(item.Name, rr) && normalizeTXTValue(item.Value) == normalizeTXTValue(value) {
			return item.Id.String(), nil
		}
	}
	return ``, nil
}

// verify 连通性校验：查询账号下的域名列表（只读）
func (p *dnspodProvider) verify(ctx context.Context) error {
	body, err := p.call(ctx, `Domain.List`, map[string]string{`type`: `all`, `offset`: `0`, `length`: `1`})
	if err != nil {
		return err
	}
	_, err = parseDNSPodResponse(body)
	return err
}

// call 执行 DNSPod API 请求
func (p *dnspodProvider) call(ctx context.Context, action string, params map[string]string) ([]byte, error) {
	token := p.cred.AccessSecret
	if p.cred.AccessKey != `` {
		token = p.cred.AccessKey + `,` + p.cred.AccessSecret
	}
	form := url.Values{}
	for k, v := range params {
		form.Set(k, v)
	}
	form.Set(`login_token`, token)
	form.Set(`format`, `json`)
	form.Set(`lang`, `cn`)
	form.Set(`error_on_empty`, `no`)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, dnspodAPI+action,
		strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set(`Content-Type`, `application/x-www-form-urlencoded`)
	req.Header.Set(`User-Agent`, userAgent())
	body, status, err := doRequest(req)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, statusError(`DNSPod`, status, body)
	}
	return body, nil
}

// parseDNSPodResponse 解析并校验 DNSPod 业务状态码（1 为成功）
func parseDNSPodResponse(body []byte) (*dnspodResponse, error) {
	resp := &dnspodResponse{}
	if err := json.Unmarshal(body, resp); err != nil {
		return nil, fmt.Errorf(`解析 DNSPod 响应失败: %w`, err)
	}
	if resp.Status.Code != `1` {
		return nil, fmt.Errorf(`DNSPod 接口失败: %s (%s)`, resp.Status.Message, resp.Status.Code)
	}
	return resp, nil
}

// userAgent ACME 外呼统一 UA，便于厂商侧排障
func userAgent() string { return `GoPanel-ACME/1.0` }

// 确保实现 Provider 接口
var _ Provider = (*dnspodProvider)(nil)
