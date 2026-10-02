// provider_aliyun.go 阿里云 DNS（云解析 DNS）适配器。
//
// 走阿里云 RPC 风格接口（DescribeDomainRecords / AddDomainRecord / DeleteDomainRecord），
// 签名算法为 HMAC-SHA1 + 规范化查询串（RPC 签名 v1.0）。
package acme

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const aliyunDNSAPI = `https://alidns.aliyuncs.com/`

// aliyunProvider 阿里云 DNS 适配器
type aliyunProvider struct {
	cred *Credentials // DNS 账号凭据
}

// aliyunRecord 阿里云解析记录
type aliyunRecord struct {
	RecordId string `json:"RecordId"` // 解析记录 ID
	RR       string `json:"RR"`       // 主机记录（不含根域名）
	Value    string `json:"Value"`    // 记录值
	Type     string `json:"Type"`     // 记录类型（TXT / A 等）
}

// CreateTXT 新增 TXT 记录（记录已存在时直接复用，避免重复添加）
func (p *aliyunProvider) CreateTXT(ctx context.Context, record Record) (string, error) {
	rr, domain, err := p.resolveZone(ctx, record.Name)
	if err != nil {
		return ``, err
	}
	// 已存在同值记录时幂等返回
	if id, err := p.findRecord(ctx, domain, rr, record.Value); err != nil {
		return ``, err
	} else if id != `` {
		return id, nil
	}
	params := map[string]string{
		`Action`:           `AddDomainRecord`,
		`DomainName`:       domain,
		`RR`:               rr,
		`Type`:             `TXT`,
		`Value`:            record.Value,
		`TTL`:              `600`,
		`Format`:           `JSON`,
		`Version`:          `2015-01-09`,
		`AccessKeyId`:      p.cred.AccessKey,
		`SignatureMethod`:  `HMAC-SHA1`,
		`SignatureVersion`: `1.0`,
		`SignatureNonce`:   fmt.Sprintf(`%d`, time.Now().UnixNano()),
		`Timestamp`:        time.Now().UTC().Format(`2006-01-02T15:04:05Z`),
	}
	body, err := p.call(ctx, params)
	if err != nil {
		return ``, err
	}
	var resp struct {
		RecordId string `json:"RecordId"` // 新建记录的 ID
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return ``, fmt.Errorf(`解析阿里云响应失败: %w`, err)
	}
	return resp.RecordId, nil
}

// DeleteTXT 删除 TXT 记录（优先按记录标识删除，缺失时按「主机记录 + 值」查找）
func (p *aliyunProvider) DeleteTXT(ctx context.Context, record Record) error {
	rr, domain, err := p.resolveZone(ctx, record.Name)
	if err != nil {
		return err
	}
	id := record.ID
	if id == `` {
		if id, err = p.findRecord(ctx, domain, rr, record.Value); err != nil || id == `` {
			return err
		}
	}
	_, err = p.call(ctx, map[string]string{
		`Action`:      `DeleteDomainRecord`,
		`RecordId`:    id,
		`Format`:      `JSON`,
		`Version`:     `2015-01-09`,
		`AccessKeyId`: p.cred.AccessKey,
	})
	return err
}

// resolveZone 由完整记录名与域名解析方式推导根域名
func (p *aliyunProvider) resolveZone(ctx context.Context, name string) (rr, domain string, err error) {
	params := map[string]string{
		`Action`:      `DescribeDomainRecords`,
		`PageSize`:    `100`,
		`Format`:      `JSON`,
		`Version`:     `2015-01-09`,
		`AccessKeyId`: p.cred.AccessKey,
	}
	var lastErr error
	for _, candidate := range parentZoneCandidates(name) {
		probe := map[string]string{}
		for k, v := range params {
			probe[k] = v
		}
		probe[`DomainName`] = candidate
		body, err := p.call(ctx, probe)
		if err != nil {
			lastErr = err
			continue
		}
		var resp struct {
			Records struct {
				Record []aliyunRecord `json:"Record"` // 解析记录列表
			} `json:"DomainRecords"` // 解析记录包装层
		}
		if err := json.Unmarshal(body, &resp); err != nil {
			lastErr = err
			continue
		}
		if len(resp.Records.Record) == 0 {
			continue
		}
		r, d := splitRecordName(name, candidate)
		return r, d, nil
	}
	if lastErr != nil {
		return ``, ``, lastErr
	}
	r, d := splitRecordName(name, name)
	return r, d, nil
}

// findRecord 查询同主机记录下值匹配的 TXT 记录标识
func (p *aliyunProvider) findRecord(ctx context.Context, domain, rr, value string) (string, error) {
	body, err := p.call(ctx, map[string]string{
		`Action`:      `DescribeDomainRecords`,
		`DomainName`:  domain,
		`RRKeyWord`:   rr,
		`Type`:        `TXT`,
		`PageSize`:    `100`,
		`Format`:      `JSON`,
		`Version`:     `2015-01-09`,
		`AccessKeyId`: p.cred.AccessKey,
	})
	if err != nil {
		return ``, err
	}
	var resp struct {
		Records struct {
			Record []aliyunRecord `json:"Record"` // 解析记录列表
		} `json:"DomainRecords"` // 解析记录包装层
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return ``, fmt.Errorf(`解析阿里云解析记录失败: %w`, err)
	}
	for _, item := range resp.Records.Record {
		if item.RR == rr && normalizeTXTValue(item.Value) == normalizeTXTValue(value) {
			return item.RecordId, nil
		}
	}
	return ``, nil
}

// verify 连通性校验：列出账号下的域名（只读，签名通过即凭据有效）
func (p *aliyunProvider) verify(ctx context.Context) error {
	_, err := p.call(ctx, map[string]string{
		`Action`:      `DescribeDomains`,
		`PageSize`:    `1`,
		`Format`:      `JSON`,
		`Version`:     `2015-01-09`,
		`AccessKeyId`: p.cred.AccessKey,
	})
	return err
}

// call 执行带签名的 RPC 请求
func (p *aliyunProvider) call(ctx context.Context, params map[string]string) ([]byte, error) {
	query := aliyunSignedQuery(params, p.cred.AccessSecret)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, aliyunDNSAPI+`?`+query, nil)
	if err != nil {
		return nil, err
	}
	body, status, err := doRequest(req)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, statusError(`阿里云 DNS`, status, body)
	}
	return body, nil
}

// aliyunSignedQuery 构造阿里云 RPC v1.0 签名后的查询串
func aliyunSignedQuery(params map[string]string, secret string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var canonical strings.Builder
	for _, k := range keys {
		if canonical.Len() > 0 {
			canonical.WriteString(`&`)
		}
		canonical.WriteString(aliyunPercentEncode(k))
		canonical.WriteString(`=`)
		canonical.WriteString(aliyunPercentEncode(params[k]))
	}
	stringToSign := `GET&` + aliyunPercentEncode(`/`) + `&` + aliyunPercentEncode(canonical.String())
	mac := hmac.New(sha1.New, []byte(secret+`&`))
	mac.Write([]byte(stringToSign))
	signature := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	out := canonical.String() + `&Signature=` + aliyunPercentEncode(signature)
	return out
}

// aliyunPercentEncode 阿里云要求的百分号编码（空格为 %20 而非 +）
func aliyunPercentEncode(v string) string {
	encoded := url.QueryEscape(v)
	encoded = strings.ReplaceAll(encoded, `+`, `%20`)
	encoded = strings.ReplaceAll(encoded, `*`, `%2A`)
	encoded = strings.ReplaceAll(encoded, `%7E`, `~`)
	return encoded
}

// 确保 aliyunProvider 实现 Provider 接口（编译期校验）
var _ Provider = (*aliyunProvider)(nil)
