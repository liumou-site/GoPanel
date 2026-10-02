// CheckResponses.go 规则体检读操作响应体（出参）。
package firewall

// RuleCheckResult 防火墙规则体检结果（GET /firewall/rules/check）。
type RuleCheckResult struct {
	Healthy       bool         `json:"healthy"`        // 是否未发现任何问题
	Total         int          `json:"total"`          // 参与体检的规则条数（不含已剔除的 Docker 规则）
	SkippedDocker int          `json:"skipped_docker"` // 因属于 Docker 自动配置而跳过体检的规则条数
	Issues        []*RuleIssue `json:"issues"`         // 问题列表（空表示未发现问题）
}

// RuleIssue 单条规则问题。
type RuleIssue struct {
	Level      string  `json:"level"`      // 级别 warning / info
	Code       string  `json:"code"`       // 问题类型
	Title      string  `json:"title"`      // 问题标题
	Detail     string  `json:"detail"`     // 问题说明（为什么算问题）
	Suggestion string  `json:"suggestion"` // 建议处理方式
	Rules      []*Rule `json:"rules"`      // 相关规则（便于前端对照处理）
}
