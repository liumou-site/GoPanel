// records.go DNS 记录只读查看（云平台账号源）。
//
// 厂商「列域名 / 列记录」能力由 acme 适配层实现并经 RecordSourceFactory
// 注入（dnsaccount 反向依赖 acme 会形成包循环）；凭据经 Resolve 解密，
// 非 enabled 账号直接拒绝。
package dnsaccount

import (
	"context"
	"fmt"
)

// DNSRecordItem 统一的解析记录只读视图（云平台源）
type DNSRecordItem struct {
	ID     string `json:"id"`               // 厂商侧记录标识
	Domain string `json:"domain,omitempty"` // 所属主域名
	Host   string `json:"host"`             // 主机记录（@ 为根域名）
	Type   string `json:"type"`             // 记录类型
	Value  string `json:"value"`            // 记录值
	TTL    int    `json:"ttl"`              // TTL（秒）
	Status string `json:"status,omitempty"` // 启用 / 暂停（无此概念留空）
	Remark string `json:"remark,omitempty"` // 备注
}

// RecordSource 支持只读列出解析记录的厂商适配器
type RecordSource interface {
	// ListDomains 账号下的域名（zone）列表
	ListDomains(ctx context.Context) ([]string, error)
	// ListRecords 指定域名下的解析记录；hostKeyword 非空时按主机记录模糊过滤
	ListRecords(ctx context.Context, domain, hostKeyword string) ([]DNSRecordItem, error)
}

// recordSourceFactory 厂商记录列表器构建器（应用启动时由 acme 适配层注入一次）
var recordSourceFactory func(ctx context.Context, cred *Credentials) (RecordSource, error)

// RegisterRecordSourceFactory 注入记录列表器构建器（应用启动时调用一次）
func RegisterRecordSourceFactory(fn func(ctx context.Context, cred *Credentials) (RecordSource, error)) {
	recordSourceFactory = fn
}

// sourceOf 解密账号凭据并构建厂商记录列表器
func (s *Service) sourceOf(ctx context.Context, uuid string) (RecordSource, error) {
	if recordSourceFactory == nil {
		return nil, fmt.Errorf(`解析记录查看功能未装配，请重启面板后重试`)
	}
	cred, err := s.Resolve(uuid)
	if err != nil {
		return nil, err
	}
	return recordSourceFactory(ctx, cred)
}

// ListDomains 账号下的域名列表
func (s *Service) ListDomains(ctx context.Context, uuid string) ([]string, error) {
	src, err := s.sourceOf(ctx, uuid)
	if err != nil {
		return nil, err
	}
	return src.ListDomains(ctx)
}

// ListRecords 域名下的解析记录（hostKeyword 非空时按主机记录模糊过滤）
func (s *Service) ListRecords(
	ctx context.Context, uuid, domain, hostKeyword string,
) ([]DNSRecordItem, error) {
	src, err := s.sourceOf(ctx, uuid)
	if err != nil {
		return nil, err
	}
	return src.ListRecords(ctx, domain, hostKeyword)
}
