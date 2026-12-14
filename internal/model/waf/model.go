// Package waf Web 应用防火墙（WAF）域。
//
// 基于 Coraza 引擎（Go 实现的 ModSecurity 规则兼容 WAF）与其 nginx 连接器
// （coraza-nginx，load_module 加载），由面板统一管理：
//   - 全局设置：开关 / 模式（detect 检测、block 拦截）/ OWASP CRS 规则集 / 审计日志；
//   - 站点级设置：反向代理站点（reverse_proxy.uuid）逐个开关与模式；
//   - 自定义规则：SecLang 语法的规则条目，落库 + 渲染进规则文件；
//   - 审计日志：解析 coraza（ModSecurity 审计格式）日志并分页展示。
package waf

// WafSetting 全局 WAF 设置（单行记录，主键恒为 1）。
type WafSetting struct {
	Id                uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                                                // 主键（恒为 1）
	Enabled           string `gorm:"column:enabled;size:3" json:"enabled" xml:"enabled"`                                     // 全局开关 on/off
	Mode              string `gorm:"column:mode;size:10" json:"mode" xml:"mode"`                                             // 模式 detect / block
	CrsEnabled        string `gorm:"column:crs_enabled;size:3" json:"crs_enabled" xml:"crs_enabled"`                         // OWASP CRS 规则集开关 on/off
	AuditEnabled      string `gorm:"column:audit_enabled;size:3" json:"audit_enabled" xml:"audit_enabled"`                   // 审计日志开关 on/off
	RequestBodyAccess string `gorm:"column:request_body_access;size:3" json:"request_body_access" xml:"request_body_access"` // 请求体检查 on/off
	Created           uint   `gorm:"column:created" json:"created" xml:"created"`                                            // 创建时间（Unix 秒）
	Updated           uint   `gorm:"column:updated" json:"updated" xml:"updated"`                                            // 更新时间（Unix 秒）
}

// TableName 表名
func (WafSetting) TableName() string { return `waf_setting` }

// WafCustomRule 自定义 WAF 规则（SecLang 单条，渲染时按启用状态写入规则文件）。
type WafCustomRule struct {
	Id      uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`            // 主键
	Name    string `gorm:"column:name;size:64" json:"name" xml:"name"`         // 规则名称
	Rule    string `gorm:"column:rule;type:text" json:"rule" xml:"rule"`       // SecLang 规则内容（SecRule/SecAction 单条）
	Enabled string `gorm:"column:enabled;size:3" json:"enabled" xml:"enabled"` // 是否启用 on/off
	Remark  string `gorm:"column:remark;size:255" json:"remark" xml:"remark"`  // 备注
	Created uint   `gorm:"column:created" json:"created" xml:"created"`        // 创建时间
	Updated uint   `gorm:"column:updated" json:"updated" xml:"updated"`        // 更新时间
}

// TableName 表名
func (WafCustomRule) TableName() string { return `waf_custom_rule` }

// WafSiteRule 站点级 WAF 规则（绑定反向代理站点 uuid）。
type WafSiteRule struct {
	Id       uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                               // 主键
	SiteUuid string `gorm:"column:site_uuid;size:36;uniqueIndex" json:"site_uuid" xml:"site_uuid"` // 站点 uuid（reverse_proxy.uuid）
	Enabled  string `gorm:"column:enabled;size:3" json:"enabled" xml:"enabled"`                    // 站点 WAF 开关 on/off
	Mode     string `gorm:"column:mode;size:10" json:"mode" xml:"mode"`                            // 站点模式 detect / block
	Created  uint   `gorm:"column:created" json:"created" xml:"created"`                           // 创建时间
	Updated  uint   `gorm:"column:updated" json:"updated" xml:"updated"`                           // 更新时间
}

// TableName 表名
func (WafSiteRule) TableName() string { return `waf_site_rule` }

// 取值常量
const (
	// ModeDetect 检测模式（SecRuleEngine DetectionOnly：记录不拦截）
	ModeDetect = `detect`
	// ModeBlock 拦截模式（SecRuleEngine On：命中即拦截）
	ModeBlock = `block`
	// FlagOn / FlagOff 开关字面量
	FlagOn  = `on`
	FlagOff = `off`
)

// WafApplyResponse WAF 配置应用响应。
type WafApplyResponse struct {
	// Message 应用结果说明
	Message string `json:"message"`
}
