// check_report.go 体检结果的可读描述与排序。
//
// 判定逻辑在各 check_*.go 里，这里只负责把结论写成人话：
// 规则的简短描述、动作 / 地址的空值展示、问题排序。
package firewall

import (
	"sort"
	"strings"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
)

// describeRule 生成规则的简短可读描述，用于问题说明。
func describeRule(r *firewalldata.Rule) string {
	parts := make([]string, 0, 5)
	if action := strings.TrimSpace(r.Action); strings.Compare(action, ``) != 0 {
		parts = append(parts, actionText(action))
	}
	proto := normalizeProtocol(r.Protocol)
	if strings.Compare(proto, ``) != 0 {
		parts = append(parts, proto)
	}
	if port := strings.TrimSpace(r.Port); strings.Compare(port, ``) != 0 {
		parts = append(parts, `端口 `+port)
	} else if strings.Compare(proto, ``) != 0 {
		parts = append(parts, `全部端口`)
	}
	parts = append(parts, `来源 `+addressText(r.Source))
	if dest := strings.TrimSpace(r.Dest); strings.Compare(dest, ``) != 0 {
		parts = append(parts, `目标 `+dest)
	}
	return strings.Join(parts, ` `)
}

// actionText 动作的中文描述。
func actionText(action string) string {
	switch Action(strings.ToLower(strings.TrimSpace(action))) {
	case ActionAllow:
		return `放行`
	case ActionDeny:
		return `拒绝`
	case ActionReject:
		return `拒绝(ICMP)`
	default:
		return action
	}
}

// addressText 地址的空值展示。
func addressText(addr string) string {
	if strings.Compare(strings.TrimSpace(addr), ``) == 0 {
		return `任意`
	}
	return addr
}

// sortIssues 问题排序：warning 在前，同级按类型稳定排列。
func sortIssues(issues []*firewalldata.RuleIssue) {
	weight := map[string]int{`warning`: 0, `info`: 1}
	sort.SliceStable(issues, func(i, j int) bool {
		if weight[issues[i].Level] != weight[issues[j].Level] {
			return weight[issues[i].Level] < weight[issues[j].Level]
		}
		return issues[i].Code < issues[j].Code
	})
}
