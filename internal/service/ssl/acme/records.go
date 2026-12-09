// records.go 解析记录只读查询：泛化各厂商「列域名 / 列记录」能力。
//
// 供面板「DNS 解析记录」页的云平台源使用（与 ACME 签发无关）：
// 各厂商适配器按需实现 RecordSource；主机记录统一为相对域名的 RR 形态
// （@ 表示根域名），状态统一为「启用 / 暂停」文案（无此概念的厂商留空）。
package acme

import (
	"context"
	"fmt"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/service/dnsaccount"
)

// DomainRecord 统一的解析记录只读视图
type DomainRecord struct {
	ID     string `json:"id"`               // 厂商侧记录标识
	Domain string `json:"domain,omitempty"` // 所属主域名
	Host   string `json:"host"`             // 主机记录（@ 为根域名）
	Type   string `json:"type"`             // 记录类型
	Value  string `json:"value"`            // 记录值
	TTL    int    `json:"ttl"`              // TTL（秒）
	Status string `json:"status,omitempty"` // 启用 / 暂停（无此概念留空）
	Remark string `json:"remark,omitempty"` // 备注（多数厂商无）
}

// RecordSource 支持只读列出解析记录的厂商适配器
type RecordSource interface {
	// ListDomains 账号下的域名（zone）列表
	ListDomains(ctx context.Context) ([]string, error)
	// ListRecords 指定域名下的解析记录；hostKeyword 非空时按主机记录模糊过滤
	ListRecords(ctx context.Context, domain, hostKeyword string) ([]DomainRecord, error)
}

// rrMatches 主机记录模糊匹配（大小写不敏感的包含匹配；空关键字全通过）
func rrMatches(rr, keyword string) bool {
	if keyword = strings.TrimSpace(keyword); strings.Compare(keyword, ``) == 0 {
		return true
	}
	return strings.Contains(strings.ToLower(rr), strings.ToLower(keyword))
}

// rrStatus 记录状态文案归一化（各家取值映射到 启用 / 暂停）
func rrStatus(v string) string {
	switch strings.ToUpper(strings.TrimSpace(v)) {
	case `ENABLE`, `ENABLED`, `ACTIVE`:
		return `启用`
	case `PAUSE`, `PAUSED`, `DISABLE`, `DISABLED`:
		return `暂停`
	}
	return ``
}

// stripZoneSuffix 从完整记录名剥离域名后缀得到主机记录（@ 表示根域名）
func stripZoneSuffix(fqdn, domain string) string {
	name := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(fqdn)), `.`)
	domain = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(domain)), `.`)
	if strings.Compare(domain, ``) == 0 || strings.Compare(name, ``) == 0 || strings.Compare(name, domain) == 0 {
		return `@`
	}
	return strings.TrimSuffix(name, `.`+domain)
}

// recordSourceBridge 把 acme 侧 RecordSource 适配为 dnsaccount.RecordSource
// （两侧记录视图类型不同，逐字段转换）。
type recordSourceBridge struct {
	src RecordSource
}

func (b *recordSourceBridge) ListDomains(ctx context.Context) ([]string, error) {
	return b.src.ListDomains(ctx)
}

func (b *recordSourceBridge) ListRecords(
	ctx context.Context, domain, hostKeyword string,
) ([]dnsaccount.DNSRecordItem, error) {
	records, err := b.src.ListRecords(ctx, domain, hostKeyword)
	if err != nil {
		return nil, err
	}
	out := make([]dnsaccount.DNSRecordItem, 0, len(records))
	for _, r := range records {
		out = append(out, dnsaccount.DNSRecordItem{
			ID: r.ID, Domain: r.Domain, Host: r.Host, Type: r.Type,
			Value: r.Value, TTL: r.TTL, Status: r.Status, Remark: r.Remark,
		})
	}
	return out, nil
}

// NewRecordSource 由托管 DNS 账号凭据构建解析记录列表器。
//
// dnsaccount 服务经 RegisterRecordSourceFactory 注入本函数（该包反向依赖
// acme 会形成包循环，由调用方桥接）。厂商未实现 RecordSource 时报不支持。
func NewRecordSource(_ context.Context, cred *dnsaccount.Credentials) (dnsaccount.RecordSource, error) {
	if cred == nil {
		return nil, fmt.Errorf(`%w: 缺少 DNS 账号凭据`, ErrProviderUnsupported)
	}
	p, err := NewProvider(&Credentials{
		Provider:     cred.Provider,
		AccessKey:    cred.AccessKey,
		AccessSecret: cred.AccessSecret,
		APIToken:     cred.APIToken,
		Region:       cred.Region,
	})
	if err != nil {
		return nil, err
	}
	src, ok := p.(RecordSource)
	if !ok {
		return nil, fmt.Errorf(`%w: %s 暂不支持解析记录查看`, ErrProviderUnsupported, cred.Provider)
	}
	return &recordSourceBridge{src: src}, nil
}
