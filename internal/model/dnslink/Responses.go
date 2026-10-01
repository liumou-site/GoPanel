// Responses.go dns-go 联动域的读操作响应体（出参）。
package dnslink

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
