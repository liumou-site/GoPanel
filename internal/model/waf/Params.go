// Params.go waf 域的查询 / 请求参数。
package waf

// WafLogQuery 审计日志查询参数。
type WafLogQuery struct {
	Page     int    `json:"page" form:"page"`           // 页码（缺省 1）
	PageSize int    `json:"page_size" form:"page_size"` // 每页条数（缺省 20）
	Keyword  string `json:"keyword" form:"keyword"`     // 关键字（匹配 IP / URL / 规则消息）
}

// WafRuleQuery 自定义规则查询参数。
type WafRuleQuery struct {
	Page     int    `json:"page" form:"page"`
	PageSize int    `json:"page_size" form:"page_size"`
	Enabled  string `json:"enabled" form:"enabled"` // 按开关筛选（on/off，空=全部）
}

// WafCustomRuleSave 自定义规则新增 / 更新请求体。
type WafCustomRuleSave struct {
	Name    string `json:"name"`    // 规则名称（必填）
	Rule    string `json:"rule"`    // SecLang 规则内容（必填）
	Enabled string `json:"enabled"` // 是否启用 on/off（缺省 on）
	Remark  string `json:"remark"`  // 备注
}

// WafSettingsSave 全局设置保存请求体。
type WafSettingsSave struct {
	Enabled           string `json:"enabled"`             // 全局开关 on/off
	Mode              string `json:"mode"`                // 模式 detect / block
	CrsEnabled        string `json:"crs_enabled"`         // OWASP CRS 规则集开关 on/off
	AuditEnabled      string `json:"audit_enabled"`       // 审计日志开关 on/off
	RequestBodyAccess string `json:"request_body_access"` // 请求体检查 on/off
}

// WafSiteSave 站点级规则保存请求体。
type WafSiteSave struct {
	Enabled string `json:"enabled"` // 站点 WAF 开关 on/off
	Mode    string `json:"mode"`    // 站点模式 detect / block
}
