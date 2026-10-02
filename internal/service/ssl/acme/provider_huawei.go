// provider_huawei.go 华为云 DNS 适配器。
//
// 华为云 DNS 使用「AK/SK + 请求签名（SDK-HMAC-SHA256）」，Zone 与记录
// 分两级管理：先按域名后缀匹配 Zone，再在该 Zone 下创建 / 删除 TXT 记录。
package acme

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const huaweiDNSAPI = `https://dns.myhuaweicloud.com`

// huaweiProvider 华为云 DNS 适配器
type huaweiProvider struct {
	cred *Credentials // DNS 账号凭据
}

// huaweiZone 华为云解析 Zone
type huaweiZone struct {
	ID   string `json:"id"`   // Zone ID
	Name string `json:"name"` // Zone 域名
}

// huaweiRecord 华为云解析记录
type huaweiRecord struct {
	ID      string   `json:"id"`      // 记录 ID
	Name    string   `json:"name"`    // 记录名（完整域名）
	Type    string   `json:"type"`    // 记录类型（TXT 等）
	Records []string `json:"records"` // 记录值列表
}

// CreateTXT 新增 TXT 记录
func (p *huaweiProvider) CreateTXT(ctx context.Context, record Record) (string, error) {
	zoneID, _, err := p.resolveZone(ctx, record.Name)
	if err != nil {
		return ``, err
	}
	if id, err := p.findRecord(ctx, zoneID, record.Name, record.Value); err != nil {
		return ``, err
	} else if id != `` {
		return id, nil
	}
	payload := map[string]interface{}{
		`name`:    record.Name,
		`type`:    `TXT`,
		`ttl`:     300,
		`records`: []string{record.Value},
	}
	body, err := p.call(ctx, http.MethodPost, fmt.Sprintf(`/v2/zones/%s/recordsets`, zoneID), payload)
	if err != nil {
		return ``, err
	}
	var result huaweiRecord
	if err := json.Unmarshal(body, &result); err != nil {
		return ``, fmt.Errorf(`解析华为云响应失败: %w`, err)
	}
	return result.ID, nil
}

// DeleteTXT 删除 TXT 记录
func (p *huaweiProvider) DeleteTXT(ctx context.Context, record Record) error {
	zoneID, _, err := p.resolveZone(ctx, record.Name)
	if err != nil {
		return err
	}
	id := record.ID
	if id == `` {
		if id, err = p.findRecord(ctx, zoneID, record.Name, record.Value); err != nil || id == `` {
			return err
		}
	}
	_, err = p.call(ctx, http.MethodDelete, fmt.Sprintf(`/v2/zones/%s/recordsets/%s`, zoneID, id), nil)
	return err
}

// resolveZone 按域名后缀匹配 Zone
func (p *huaweiProvider) resolveZone(ctx context.Context, name string) (string, string, error) {
	body, err := p.call(ctx, http.MethodGet,
		endpointURL(`/v2/zones`, map[string]string{`limit`: `500`}), nil)
	if err != nil {
		return ``, ``, err
	}
	var resp struct {
		Zones []huaweiZone `json:"zones"` // Zone 列表
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return ``, ``, fmt.Errorf(`解析华为云 Zone 列表失败: %w`, err)
	}
	lower := strings.ToLower(strings.TrimSuffix(name, `.`))
	best := huaweiZone{}
	for _, zone := range resp.Zones {
		z := strings.ToLower(strings.TrimSuffix(zone.Name, `.`))
		if z == `` {
			continue
		}
		if lower == z || strings.HasSuffix(lower, `.`+z) {
			if len(z) > len(best.Name) {
				best = zone
			}
		}
	}
	if best.ID == `` {
		return ``, ``, fmt.Errorf(`华为云账号下未找到 %s 对应的域名`, name)
	}
	return best.ID, best.Name, nil
}

// findRecord 查询同值 TXT 记录
func (p *huaweiProvider) findRecord(ctx context.Context, zoneID, name, value string) (string, error) {
	body, err := p.call(ctx, http.MethodGet,
		endpointURL(fmt.Sprintf(`/v2/zones/%s/recordsets`, zoneID), map[string]string{
			`type`: `TXT`,
			`name`: name,
		}), nil)
	if err != nil {
		return ``, err
	}
	var resp struct {
		Recordsets []huaweiRecord `json:"recordsets"` // 记录列表
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return ``, fmt.Errorf(`解析华为云记录失败: %w`, err)
	}
	for _, item := range resp.Recordsets {
		for _, v := range item.Records {
			if normalizeTXTValue(v) == normalizeTXTValue(value) {
				return item.ID, nil
			}
		}
	}
	return ``, nil
}

// verify 连通性校验：查询账号下的 Zone 列表（只读）
func (p *huaweiProvider) verify(ctx context.Context) error {
	_, err := p.call(ctx, http.MethodGet, endpointURL(`/v2/zones`, map[string]string{`limit`: `1`}), nil)
	return err
}

// call 执行华为云请求（SDK-HMAC-SHA256 签名）
func (p *huaweiProvider) call(ctx context.Context, method, path string, payload interface{}) ([]byte, error) {
	var bodyStr string
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		bodyStr = string(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, huaweiDNSAPI+path, strings.NewReader(bodyStr))
	if err != nil {
		return nil, err
	}
	req.Header.Set(`Content-Type`, `application/json`)
	req.Header.Set(`User-Agent`, userAgent())
	huaweiSign(req, p.cred.AccessKey, p.cred.AccessSecret, bodyStr)

	body, status, err := doRequest(req)
	if err != nil {
		return nil, err
	}
	if status >= http.StatusBadRequest {
		return nil, statusError(`华为云 DNS`, status, body)
	}
	return body, nil
}

// huaweiSign 按华为云 SDK-HMAC-SHA256 规范签名
func huaweiSign(req *http.Request, ak, sk, body string) {
	now := time.Now().UTC()
	req.Header.Set(`Host`, req.URL.Host)
	req.Header.Set(`X-Sdk-Date`, now.Format(`20060102T150405Z`))

	canonicalURI := req.URL.EscapedPath()
	if canonicalURI == `` {
		canonicalURI = `/`
	}
	// url.Values.Encode 会按 key 排序并做规范化编码，符合华为云要求
	canonicalQuery := req.URL.Query().Encode()
	signedHeaders := []string{`content-type`, `host`, `x-sdk-date`}
	canonicalHeaders := fmt.Sprintf("content-type:%s\nhost:%s\nx-sdk-date:%s\n",
		req.Header.Get(`Content-Type`), req.URL.Host, req.Header.Get(`X-Sdk-Date`))
	payloadHash := sha256Hex(body)
	canonicalRequest := strings.Join([]string{
		strings.ToUpper(req.Method), canonicalURI, canonicalQuery,
		canonicalHeaders, strings.Join(signedHeaders, `;`), payloadHash,
	}, "\n")

	algorithm := `SDK-HMAC-SHA256`
	stringToSign := strings.Join([]string{
		algorithm, req.Header.Get(`X-Sdk-Date`), sha256Hex(canonicalRequest),
	}, "\n")

	mac := hmac.New(sha256.New, []byte(sk))
	mac.Write([]byte(stringToSign))
	signature := hex.EncodeToString(mac.Sum(nil))
	req.Header.Set(`Authorization`, fmt.Sprintf(
		`%s Access=%s, SignedHeaders=%s, Signature=%s`,
		algorithm, ak, strings.Join(signedHeaders, `;`), signature))
}

// sha256Hex 计算 SHA-256 十六进制摘要
func sha256Hex(v string) string {
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:])
}

// 确保实现 Provider 接口
var _ Provider = (*huaweiProvider)(nil)
