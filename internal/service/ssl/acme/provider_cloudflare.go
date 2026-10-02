// provider_cloudflare.go Cloudflare DNS 适配器。
//
// 使用 Cloudflare API v4：按名称自动定位 Zone，再创建 / 删除 TXT 记录。
// 认证优先使用 API Token（Bearer），兼容 Global API Key 模式。
package acme

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

const cloudflareAPI = `https://api.cloudflare.com/client/v4`

// cloudflareProvider Cloudflare 适配器
type cloudflareProvider struct {
	cred *Credentials // DNS 账号凭据
}

// cloudflareResponse Cloudflare 统一响应结构
type cloudflareResponse struct {
	Success bool `json:"success"` // 请求是否成功
	Errors  []struct {
		Code    int    `json:"code"`    // 错误码
		Message string `json:"message"` // 错误描述
	} `json:"errors"` // 错误列表
	Result json.RawMessage `json:"result"` // 返回结果原始 JSON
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
	payload := map[string]interface{}{
		`type`:    `TXT`,
		`name`:    record.Name,
		`content`: record.Value,
		`ttl`:     60,
	}
	body, err := p.call(ctx, http.MethodPost, fmt.Sprintf(`/zones/%s/dns_records`, zoneID), payload)
	if err != nil {
		return ``, err
	}
	var result struct {
		ID string `json:"id"` // 新建记录的 ID
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return ``, fmt.Errorf(`解析 Cloudflare 响应失败: %w`, err)
	}
	return result.ID, nil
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
	_, err = p.call(ctx, http.MethodDelete, fmt.Sprintf(`/zones/%s/dns_records/%s`, zoneID, id), nil)
	return err
}

// resolveZone 逐个候选根域名查询 Zone
func (p *cloudflareProvider) resolveZone(ctx context.Context, name string) (string, error) {
	var lastErr error
	for _, candidate := range parentZoneCandidates(name) {
		body, err := p.call(ctx, http.MethodGet,
			endpointURL(`/zones`, map[string]string{`name`: candidate, `per_page`: `1`}), nil)
		if err != nil {
			lastErr = err
			continue
		}
		var zones []struct {
			ID string `json:"id"` // Zone ID
		}
		if err := json.Unmarshal(body, &zones); err != nil {
			lastErr = err
			continue
		}
		if len(zones) > 0 && zones[0].ID != `` {
			return zones[0].ID, nil
		}
	}
	if lastErr != nil {
		return ``, lastErr
	}
	return ``, fmt.Errorf(`cloudflare 账号下未找到 %s 对应的域名`, name)
}

// findRecord 查询同值 TXT 记录
func (p *cloudflareProvider) findRecord(ctx context.Context, zoneID, name, value string) (string, error) {
	body, err := p.call(ctx, http.MethodGet,
		endpointURL(fmt.Sprintf(`/zones/%s/dns_records`, zoneID), map[string]string{
			`type`: `TXT`,
			`name`: name,
		}), nil)
	if err != nil {
		return ``, err
	}
	var records []struct {
		ID      string `json:"id"`      // 记录 ID
		Content string `json:"content"` // 记录值
	}
	if err := json.Unmarshal(body, &records); err != nil {
		return ``, fmt.Errorf(`解析 Cloudflare 记录失败: %w`, err)
	}
	for _, item := range records {
		if normalizeTXTValue(item.Content) == normalizeTXTValue(value) {
			return item.ID, nil
		}
	}
	return ``, nil
}

// verify 连通性校验：查询账号下的 Zone 列表（只读）
func (p *cloudflareProvider) verify(ctx context.Context) error {
	_, err := p.call(ctx, http.MethodGet, endpointURL(`/zones`, map[string]string{`per_page`: `1`}), nil)
	return err
}

// call 执行 Cloudflare API 请求并返回 result 部分
func (p *cloudflareProvider) call(ctx context.Context, method, path string, payload interface{}) ([]byte, error) {
	var reader *strings.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		reader = strings.NewReader(string(raw))
	} else {
		reader = strings.NewReader(``)
	}
	req, err := http.NewRequestWithContext(ctx, method, cloudflareAPI+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set(`Content-Type`, `application/json`)
	req.Header.Set(`User-Agent`, userAgent())
	p.authorize(req)

	body, status, err := doRequest(req)
	if err != nil {
		return nil, err
	}
	if status >= http.StatusBadRequest {
		return nil, statusError(`Cloudflare`, status, body)
	}
	resp := &cloudflareResponse{}
	if err := json.Unmarshal(body, resp); err != nil {
		return nil, fmt.Errorf(`解析 Cloudflare 响应失败: %w`, err)
	}
	if !resp.Success {
		message := `未知错误`
		if len(resp.Errors) > 0 {
			message = fmt.Sprintf(`%s (%d)`, resp.Errors[0].Message, resp.Errors[0].Code)
		}
		return nil, fmt.Errorf(`cloudflare 接口失败: %s`, message)
	}
	return resp.Result, nil
}

// authorize 设置认证头：AccessKey + Secret 视为 Global API Key 模式
func (p *cloudflareProvider) authorize(req *http.Request) {
	if strings.TrimSpace(p.cred.AccessKey) != `` && strings.TrimSpace(p.cred.AccessSecret) != `` {
		req.Header.Set(`X-Auth-Email`, p.cred.AccessKey)
		req.Header.Set(`X-Auth-Key`, p.cred.AccessSecret)
		return
	}
	token := p.cred.APIToken
	if token == `` {
		token = p.cred.AccessSecret
	}
	req.Header.Set(`Authorization`, `Bearer `+token)
}

// 确保实现 Provider 接口
var _ Provider = (*cloudflareProvider)(nil)
