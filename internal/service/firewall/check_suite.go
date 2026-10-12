// check_suite.go 规则体检的编排：决定「体检哪些规则、按什么顺序、如何汇总」。
//
// 单项判定逻辑（重复 / 宽放行 / 影子 / 已配置未生效）在 check.go，
// 这里只负责把它们组装起来。
package firewall

import (
	"strings"

	firewalldata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/firewall"
)

// CheckRules 纯函数体检：便于单测覆盖各类规则组合。
//
// 规则按「表/链」分组后分别体检，再做一次全局重复检查：
//   - 影子规则只在同一链内有先后顺序，跨链比较没有意义
//     （iptables 的 INPUT 与 DOCKER 链各自独立，谁先谁后由跳转关系决定）；
//   - 重复规则是「同样的规则出现了多份」，跨链重复同样值得提示
//     （同一条件写在两条链里，删除时最容易删错）。
func CheckRules(rules []*firewalldata.Rule) *firewalldata.RuleCheckResult {
	result := &firewalldata.RuleCheckResult{
		Total:  len(rules),
		Issues: make([]*firewalldata.RuleIssue, 0, 3),
	}
	result.Issues = append(result.Issues, duplicateIssues(rules)...)
	result.Issues = append(result.Issues, wideOpenIssues(rules)...)
	result.Issues = append(result.Issues, configuredOnlyIssues(rules)...)
	for _, group := range groupByChain(rules) {
		result.Issues = append(result.Issues, shadowedIssues(group)...)
	}
	sortIssues(result.Issues)
	result.Healthy = len(result.Issues) == 0
	return result
}

// groupByChain 按「表/链」把规则分组，保持组内原有顺序。
//
// iptables 规则的 Zone 形如 filter/INPUT、nat/PREROUTING；
// firewalld/ufw 的 Zone 只有区域名（或为空），会自然归入同一组。
func groupByChain(rules []*firewalldata.Rule) [][]*firewalldata.Rule {
	groups := map[string][]*firewalldata.Rule{}
	order := make([]string, 0, len(rules))
	for _, r := range rules {
		key := strings.TrimSpace(r.Zone)
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], r)
	}
	out := make([][]*firewalldata.Rule, 0, len(order))
	for _, key := range order {
		out = append(out, groups[key])
	}
	return out
}
