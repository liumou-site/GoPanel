// check_detect.go 规则体检的三类「靠规则文本就能断定」的问题。
//
//   - 重复规则：完全相同的规则出现多次（人为重复添加，多套工具配置叠加）；
//   - 宽放行：放行全部来源的 accept（防火墙开着等于没开）；
//   - 影子规则：同一方向上先出现的规则已经覆盖了后面的规则，后者永不生效。
//
// 第四类问题「已配置未生效」看的是规则的生效状态而非规则文本，见 check_configured.go。
package firewall

import (
	"fmt"
	"sort"
	"strings"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
)

// duplicateIssues 找出完全相同的重复规则（保留一条即可，其余为冗余）。
func duplicateIssues(rules []*firewalldata.Rule) []*firewalldata.RuleIssue {
	groups := map[string][]*firewalldata.Rule{}
	order := make([]string, 0, len(rules))
	for _, r := range rules {
		key := ruleFingerprint(r)
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], r)
	}
	issues := make([]*firewalldata.RuleIssue, 0, 1)
	for _, key := range order {
		group := groups[key]
		if len(group) < 2 {
			continue
		}
		issues = append(issues, &firewalldata.RuleIssue{
			Level:      `warning`,
			Code:       IssueDuplicate,
			Title:      fmt.Sprintf(`存在 %d 条完全相同的规则`, len(group)),
			Detail:     `重复规则不影响最终匹配结果，但会让规则表难以维护，删除时也容易删错：` + describeRule(group[0]),
			Suggestion: `保留一条，其余删除；若来自多套工具（面板 / 手工脚本 / 其他管理器）叠加，建议统一由一处维护`,
			Rules:      group,
		})
	}
	return issues
}

// wideOpenIssues 找出「放行任意来源」的规则。
//
// 单看一条规则不够：放行任意来源的 80/tcp 可能正是预期的 Web 服务，
// 因此整表都是宽放行时才升级为 warning，其余记为 info 提示。
func wideOpenIssues(rules []*firewalldata.Rule) []*firewalldata.RuleIssue {
	open := make([]*firewalldata.Rule, 0, 4)
	for _, r := range rules {
		if !isWideOpen(r) {
			continue
		}
		open = append(open, r)
	}
	if len(open) == 0 {
		return nil
	}
	level := `info`
	detail := `这些规则放行任意来源地址，请确认端口确实需要对外开放（限制来源网段更安全）`
	suggestion := `建议按需收窄来源（如只放行内网网段），必要时再对公网开放`
	if len(open) == len(rules) {
		level = `warning`
		detail = `当前防火墙规则全部为「放行任意来源」，任何来源都可访问对应端口，防火墙实际未起到访问控制作用`
		suggestion = `先确认这些端口是否真的需要对全网开放，再考虑收窄来源或补上默认拒绝策略`
	}
	return []*firewalldata.RuleIssue{{
		Level:      level,
		Code:       IssueWideOpen,
		Title:      fmt.Sprintf(`存在 %d 条放行任意来源的规则`, len(open)),
		Detail:     detail,
		Suggestion: suggestion,
		Rules:      open,
	}}
}

// isWideOpen 是否为「放行任意来源」的规则（来源与目标都为空）。
func isWideOpen(r *firewalldata.Rule) bool {
	if strings.Compare(string(Action(strings.ToLower(strings.TrimSpace(r.Action)))), string(ActionAllow)) != 0 {
		return false
	}
	return strings.Compare(strings.TrimSpace(r.Source), ``) == 0 && strings.Compare(strings.TrimSpace(r.Dest), ``) == 0
}

// shadowedIssues 找出被前面的规则完全覆盖、因而永不生效的规则。
//
// 规则按列表顺序逐条比较：第 i 条若被前面任意一条完全覆盖，就永远命中不到。
func shadowedIssues(rules []*firewalldata.Rule) []*firewalldata.RuleIssue {
	shadowed := map[int][]int{} // 被覆盖规则的序号 → 覆盖它的规则序号
	for i, later := range rules {
		key := matchKeyOf(later)
		if strings.Compare(key.Direction, ``) == 0 {
			continue // 方向未知时无法判定先后覆盖
		}
		for j := 0; j < i; j++ {
			if covers(matchKeyOf(rules[j]), key) {
				shadowed[i] = append(shadowed[i], j)
				continue
			}
		}
	}
	if len(shadowed) == 0 {
		return nil
	}
	indexes := make([]int, 0, len(shadowed))
	for idx := range shadowed {
		indexes = append(indexes, idx)
	}
	sort.Ints(indexes)
	issues := make([]*firewalldata.RuleIssue, 0, len(indexes))
	for _, idx := range indexes {
		behind := rules[idx]
		if len(shadowed[idx]) == 0 {
			continue
		}
		before := rules[shadowed[idx][0]]
		issues = append(issues, &firewalldata.RuleIssue{
			Level:      `warning`,
			Code:       IssueShadowed,
			Title:      `存在永不生效的规则（已被前面的规则覆盖）`,
			Detail:     fmt.Sprintf(`%s 已被更靠前的规则「%s」完全覆盖，该规则永远不会命中`, describeRule(behind), describeRule(before)),
			Suggestion: `删除无效规则，或把它调整到覆盖规则之前；若本意是「更宽松在前、更严格在后」，说明顺序需要倒过来`,
			Rules:      []*firewalldata.Rule{before, behind},
		})
	}
	return issues
}
