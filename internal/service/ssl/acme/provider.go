// provider.go DNS 服务商适配层：为 ACME DNS-01 验证创建 / 清理 TXT 记录。
//
// 设计要点：
//   - 只依赖各家开放 API 的最小面（新增记录、删除记录、查询主机记录），
//     不引入厂商 SDK，避免依赖膨胀与版本冲突；
//   - 凭据由 dns_account 表解密后传入，适配层不落盘、不打日志；
//   - 新增记录带轮询等待，DNS 未生效前不通知 CA 校验，降低验证失败率。
package acme

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	dnsaccountdata "cnb.cool/liumou.site/GoPanel/internal/model/dnsaccount"

	"cnb.cool/liumou.site/GoPanel/internal/service/dnsaccount"
)

// ErrProviderUnsupported 不支持的 DNS 厂商
var ErrProviderUnsupported = errors.New(`不支持的 DNS 厂商`)

// Credentials DNS 账号凭据（由 dnsaccount 服务解密后传入）
type Credentials struct {
	Provider     string // DNS 厂商标识（如 aliyun / cloudflare / dnspod）
	AccessKey    string // AccessKey（部分厂商兼作账号或邮箱）
	AccessSecret string // AccessSecret（部分厂商兼作密钥）
	APIToken     string // 独立 API Token（Cloudflare / NameSilo 等优先使用）
	Region       string // 区域（华为云等需要，其余留空）
}

// Record DNS TXT 记录
type Record struct {
	// ID 厂商侧记录标识（删除时回传）
	ID string
	// Name 完整记录名（如 _acme-challenge.example.com）
	Name string
	// Value 记录值
	Value string
}

// Provider DNS 服务商适配接口
type Provider interface {
	// CreateTXT 新增 TXT 记录，返回厂商侧记录标识
	CreateTXT(ctx context.Context, record Record) (string, error)
	// DeleteTXT 删除 TXT 记录（记录不存在时不应报错）
	DeleteTXT(ctx context.Context, record Record) error
}

// NewProvider 按厂商构建适配器
func NewProvider(cred *Credentials) (Provider, error) {
	if cred == nil {
		return nil, fmt.Errorf(`%w: 缺少 DNS 账号凭据`, ErrProviderUnsupported)
	}
	switch cred.Provider {
	case dnsaccountdata.ProviderAliyun:
		return &aliyunProvider{cred: cred}, nil
	case dnsaccountdata.ProviderDNSPod:
		return &dnspodProvider{cred: cred}, nil
	case dnsaccountdata.ProviderCloudflare:
		return &cloudflareProvider{cred: cred}, nil
	case dnsaccountdata.ProviderHuaweiCloud:
		return &huaweiProvider{cred: cred}, nil
	case dnsaccountdata.ProviderNamesilo:
		return &namesiloProvider{cred: cred}, nil
	default:
		return nil, fmt.Errorf(`%w: %s`, ErrProviderUnsupported, cred.Provider)
	}
}

// NewProviderFromAccount 由托管账号构建适配器
func NewProviderFromAccount(cred *dnsaccount.Credentials) (Provider, error) {
	if cred == nil {
		return nil, fmt.Errorf(`%w: 缺少 DNS 账号凭据`, ErrProviderUnsupported)
	}
	return NewProvider(&Credentials{
		Provider:     cred.Provider,
		AccessKey:    cred.AccessKey,
		AccessSecret: cred.AccessSecret,
		APIToken:     cred.APIToken,
		Region:       cred.Region,
	})
}

// splitRecordName 把完整记录名拆成「主机记录 + 根域名」。
//
// 例：_acme-challenge.www.example.com 且 zone 为 example.com
//   - 主机记录 _acme-challenge.www
//   - 根域名 example.com
func splitRecordName(fullName, zone string) (rr, domain string) {
	fullName = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(fullName)), `.`)
	zone = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(zone)), `.`)
	if zone == `` || fullName == zone {
		return `@`, zone
	}
	return strings.TrimSuffix(fullName, `.`+zone), zone
}

// parentZoneCandidates 由完整记录名推导候选根域名，从最长到最短。
//
// 例：_acme-challenge.www.example.com →
//
//	_acme-challenge.www.example.com / www.example.com / example.com / com
//
// 供 Cloudflare 这类「无需事先知道 zone」的厂商逐个尝试。
func parentZoneCandidates(fullName string) []string {
	name := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(fullName)), `.`)
	parts := strings.Split(name, `.`)
	out := make([]string, 0, len(parts))
	for i := 0; i < len(parts); i++ {
		out = append(out, strings.Join(parts[i:], `.`))
	}
	return out
}

// waitForTXT 等待记录传播（DNS 生效前不通知 CA 校验）
//
// interval 为轮询间隔，attempts 为轮询次数；返回上下文取消 / 超时错误时调用方应终止。
func waitForTXT(ctx context.Context, interval time.Duration, attempts int) error {
	if interval <= 0 || attempts <= 0 {
		return nil
	}
	timer := time.NewTimer(interval)
	defer timer.Stop()
	for i := 0; i < attempts; i++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			timer.Reset(interval)
		}
	}
	return nil
}

// normalizeTXTValue ACME 校验值可能被厂商 API 自动加引号 / 截断，统一去引号比较
func normalizeTXTValue(v string) string {
	return strings.Trim(strings.TrimSpace(v), `"`)
}

// endpointURL 拼接 API 地址并在需要时追加查询参数
func endpointURL(base string, params map[string]string) string {
	if len(params) == 0 {
		return base
	}
	q := url.Values{}
	for k, v := range params {
		q.Set(k, v)
	}
	return base + `?` + q.Encode()
}
