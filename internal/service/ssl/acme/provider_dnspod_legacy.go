// provider_dnspod_legacy.go DNSPod 经典通道（dnsapi.cn 登录令牌）。
//
// 适用于 DNSPod 经典账号的「ID,Token」凭据：Header 中携带 login_token，
// 接口为 https://dnsapi.cn/{Action}（无官方 Go SDK，保留最小实现）。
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
		Id     json.Number `json:"id"`     // 记录 ID
		Name   string      `json:"name"`   // 主机记录
		Type   string      `json:"type"`   // 记录类型
		Value  string      `json:"value"`  // 记录值
		TTL    json.Number `json:"ttl"`    // TTL（秒）
		Status string      `json:"status"` // 状态（enable / pause）
	} `json:"records"` // 记录列表（查询时返回）
}

// legacyCreateTXT 新增 TXT 记录
func (p *dnspodProvider) legacyCreateTXT(ctx context.Context, record Record) (string, error) {
	domain, err := p.legacyResolveZone(ctx, record.Name)
	if err != nil {
		return ``, err
	}
	rr := splitRecordName(record.Name, domain)
	if id, err := p.legacyFindRecord(ctx, domain, rr, record.Value); err != nil {
		return ``, err
	} else if strings.Compare(id, ``) != 0 {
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

// legacyDeleteTXT 删除 TXT 记录
func (p *dnspodProvider) legacyDeleteTXT(ctx context.Context, record Record) error {
	domain, err := p.legacyResolveZone(ctx, record.Name)
	if err != nil {
		return err
	}
	id := record.ID
	if strings.Compare(id, ``) == 0 {
		rr := splitRecordName(record.Name, domain)
		if id, err = p.legacyFindRecord(ctx, domain, rr, record.Value); err != nil || strings.Compare(id, ``) == 0 {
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

// legacyVerify 连通性校验：查询账号下的域名列表（只读）
func (p *dnspodProvider) legacyVerify(ctx context.Context) error {
	body, err := p.call(ctx, `Domain.List`, map[string]string{`type`: `all`, `offset`: `0`, `length`: `1`})
	if err != nil {
		return err
	}
	_, err = parseDNSPodResponse(body)
	return err
}

// legacyResolveZone 通过 Domain.List 找到最匹配的根域名
func (p *dnspodProvider) legacyResolveZone(ctx context.Context, name string) (string, error) {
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
	if strings.Compare(raw.Status.Code, `1`) != 0 {
		return ``, fmt.Errorf(`DNSPod 查询域名失败: %s (%s)`, raw.Status.Message, raw.Status.Code)
	}
	lower := strings.ToLower(strings.TrimSuffix(name, `.`))
	best := ``
	for _, d := range raw.Domains {
		zone := strings.ToLower(strings.TrimSuffix(d.Name, `.`))
		if strings.Compare(zone, ``) == 0 {
			continue
		}
		if strings.Compare(lower, zone) == 0 || strings.HasSuffix(lower, `.`+zone) {
			if len(zone) > len(best) {
				best = zone
			}
		}
	}
	if strings.Compare(best, ``) == 0 {
		return ``, fmt.Errorf(`DNSPod 账号下未找到 %s 对应的域名`, name)
	}
	return best, nil
}

// legacyFindRecord 查询同主机记录下值匹配的 TXT 记录
func (p *dnspodProvider) legacyFindRecord(ctx context.Context, domain, rr, value string) (string, error) {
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
		if strings.EqualFold(item.Name, rr) && strings.Compare(normalizeTXTValue(item.Value), normalizeTXTValue(value)) == 0 {
			return item.Id.String(), nil
		}
	}
	return ``, nil
}

// call 执行 DNSPod API 请求
func (p *dnspodProvider) call(ctx context.Context, action string, params map[string]string) ([]byte, error) {
	token := p.cred.AccessSecret
	if strings.Compare(p.cred.AccessKey, ``) != 0 {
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
	if strings.Compare(resp.Status.Code, `1`) != 0 {
		return nil, fmt.Errorf(`DNSPod 接口失败: %s (%s)`, resp.Status.Message, resp.Status.Code)
	}
	return resp, nil
}
