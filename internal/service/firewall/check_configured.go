// check_configured.go 规则体检的问题类型清单与「已配置未生效」判定。
//
// 问题类型集中在此声明（各判定文件共用）；「已配置未生效」不靠规则文本推断，
// 而是看规则自带的生效状态 —— 状态由 ListRules 比对持久化配置与运行时得出
// （见 status.go）。
package firewall

import (
	"fmt"
	"strings"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
)

// 问题类型（供前端做本地化或图标区分）。
const (
	IssueDuplicate  = `duplicate_rule`   // 重复规则
	IssueShadowed   = `shadowed_rule`    // 影子规则（永不生效）
	IssueWideOpen   = `wide_open_accept` // 宽放行
	IssueConfigured = `configured_only`  // 已配置未生效
)

// configuredOnlyIssues 汇总「已配置但未生效」的规则。
//
// 这类规则的处理方式明确：让它们生效（重载防火墙）或删掉，与其它问题的
// 判定无关 —— 直接用规则自带的生效状态即可，该状态由 ListRules 比对
// 持久化配置与运行时得出（见 status.go）。
func configuredOnlyIssues(rules []*firewalldata.Rule) []*firewalldata.RuleIssue {
	pending := make([]*firewalldata.Rule, 0, 4)
	for _, r := range rules {
		if r != nil && strings.Compare(r.Status, firewalldata.RuleConfigured) == 0 {
			pending = append(pending, r)
		}
	}
	if len(pending) == 0 {
		return nil
	}
	return []*firewalldata.RuleIssue{{
		Level: `warning`,
		Code:  IssueConfigured,
		Title: fmt.Sprintf(`存在 %d 条「已配置未生效」的规则`, len(pending)),
		Detail: `这些规则已写入持久化配置，但当前运行时并未生效，流量不会按它们匹配：` +
			`重启、重新加载防火墙，或让规则重新下发生效后才会起作用`,
		Suggestion: `确认这些规则是否仍然需要：需要就让防火墙重新生效（重启 / reload），` +
			`不再需要则从配置中删除`,
		Rules: pending,
	}}
}
