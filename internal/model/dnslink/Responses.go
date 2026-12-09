// Responses.go dns-go 联动域的读操作响应体（出参）。
package dnslink

import "strings"

// ConfigResult dns-go 联动配置概览响应（GET /manager/dns/config）。
type ConfigResult struct {
	BaseURL    string `json:"base_url"`   // 基础URL
	Configured bool   `json:"configured"` // 是否已配置
	KeyMasked  string `json:"key_masked"` // 脱敏后的密钥
}

// RecordListResult dns-go 解析记录列表响应。
type RecordListResult struct {
	List  []*Record `json:"list"`  // 列表
	Total int64     `json:"total"` // 总计
	Page  int       `json:"page"`  // 页
	Size  int       `json:"size"`  // 大小
}

// OKResult dns-go 联动写操作响应（新增/编辑/删除）。
type OKResult struct {
	OK bool `json:"ok"` // 是否正常
}

// RecordView 统一解析记录视图（dns-go 与云平台账号源共用）。
type RecordView struct {
	ID         string `json:"id"`                    // 源侧记录 ID
	Domain     string `json:"domain,omitempty"`      // 所属主域名
	FullDomain string `json:"full_domain,omitempty"` // 完整域名（主域名 + 主机记录拼接）
	Host       string `json:"host"`                  // 主机记录（@ 为根）
	Type       string `json:"type"`                  // 记录类型
	Value      string `json:"value"`                 // 记录值
	TTL        int    `json:"ttl"`                   // TTL（秒）
	Status     string `json:"status,omitempty"`      // 启用 / 暂停 / active…
	Remark     string `json:"remark,omitempty"`      // 备注
}

// RecordPage 统一解析记录列表响应。
type RecordPage struct {
	List  []RecordView `json:"list"`  // 列表
	Total int64        `json:"total"` // 总计
	Page  int          `json:"page"`  // 页
	Size  int          `json:"size"`  // 每页数量
}

// DomainListResult 云平台账号下域名列表响应（GET /manager/dns/record-domains）。
type DomainListResult struct {
	Domains []string `json:"domains"` // 域名列表
}

// RecordSource 解析记录数据源状态（GET /manager/dns/sources 返回项）。
type RecordSource struct {
	Kind     string `json:"kind"`               // dnsgo / account
	ID       string `json:"id"`                 // dnsgo 固定 dnsgo；account 为账号 UUID
	Name     string `json:"name"`               // 展示名
	Provider string `json:"provider,omitempty"` // 云厂商标识（account 源）
	OK       bool   `json:"ok"`                 // 状态是否正常（仅 OK 的源可查询）
	Message  string `json:"message,omitempty"`  // 异常原因（ok=false 时）
}

// SourcesResult 解析记录数据源列表响应（GET /manager/dns/sources）。
type SourcesResult struct {
	List []RecordSource `json:"list"` // 候选数据源（含异常项与原因；仅 OK=true 可查询）
}

// FullDomainOf 由主机记录与主域名拼出完整域名（host 为空或 @ 时即域名本身；
// host 已含域名后缀时原样返回，两个数据源与前端共用同一规则）。
func FullDomainOf(host, domain string) string {
	domain = strings.TrimRight(strings.ToLower(strings.TrimSpace(domain)), `.`)
	if strings.Compare(domain, ``) == 0 {
		return ``
	}
	host = strings.TrimRight(strings.ToLower(strings.TrimSpace(host)), `.`)
	switch {
	case strings.Compare(host, ``) == 0 || strings.EqualFold(host, `@`):
		return domain
	case strings.EqualFold(host, domain) || strings.HasSuffix(host, `.`+domain):
		return host
	}
	return host + `.` + domain
}

// DomainOf 从完整域名去掉主机记录得到所属主域名后缀（多级子域无法反推，
// 返回去掉首段后的剩余部分；本函数只用于上游缺 domain 时的兜底展示）。
func DomainOf(fullDomain string) string {
	fullDomain = strings.TrimRight(strings.ToLower(strings.TrimSpace(fullDomain)), `.`)
	if i := strings.Index(fullDomain, `.`); i >= 0 {
		return fullDomain[i+1:]
	}
	return fullDomain
}
