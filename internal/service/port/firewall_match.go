package port

// 端口 ↔ 防火墙规则匹配：端口列表的「放行状态」标注与规则命中判定。
// 与 svc.go 分离仅为控制单文件行数（门禁上限 250 行），职责边界：
//   svc.go          —— 服务入口、列表 / 详情查询编排
//   firewall_match.go —— 规则匹配与放行状态判定（纯函数）

import (
	"strconv"
	"strings"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
	"cnb.cool/liumou178/GoPanel/internal/service/firewall"
)

// annotateFirewall 为端口列表填充防火墙放行状态
func annotateFirewall(list []*ListeningPort, status *firewalldata.Status, rules []*firewalldata.Rule) {
	enabled := status != nil && status.Enabled && strings.Compare(status.Backend, ``) != 0 &&
		strings.Compare(status.Backend, string(firewall.BackendNone)) != 0
	backend := ``
	if status != nil {
		backend = status.Backend
	}
	for _, item := range list {
		if item == nil {
			continue
		}
		item.FirewallID = backend
		// 非「已放行」场景统一复位，避免残留上一次的判定结果
		item.FirewallOK = false
		item.RuleID = ``
		switch {
		case status == nil || !status.Available:
			item.Firewall = fwNone
		case !enabled:
			item.Firewall = fwDisabled
		default:
			matched := matchRules(rules, item.Port, item.Protocol)
			state, rule := portFirewallState(matched)
			item.Firewall = state
			item.FirewallOK = strings.Compare(state, fwAllowed) == 0
			if rule != nil {
				item.RuleID = rule.ID
			}
		}
	}
}

// portFirewallState 依据命中的规则判断放行状态：
// 存在 allow 规则即视为已放行（allow 优先级高于 deny/reject）
func portFirewallState(rules []*firewalldata.Rule) (string, *firewalldata.Rule) {
	var denied *firewalldata.Rule
	for _, rule := range rules {
		if rule == nil {
			continue
		}
		switch firewall.Action(rule.Action) {
		case firewall.ActionAllow:
			return fwAllowed, rule
		case firewall.ActionDeny, firewall.ActionReject:
			if denied == nil {
				denied = rule
			}
		}
	}
	if denied != nil {
		return fwDenied, denied
	}
	return fwUnknown, nil
}

// matchRules 筛选出与端口 + 协议相关的规则（不含来源限制的放行规则同样视为相关）
func matchRules(rules []*firewalldata.Rule, portNum int, protocol string) []*firewalldata.Rule {
	if len(rules) == 0 {
		return nil
	}
	protocol = strings.ToLower(strings.TrimSpace(protocol))
	out := make([]*firewalldata.Rule, 0, 4)
	for _, rule := range rules {
		if rule == nil || strings.Compare(rule.Port, ``) == 0 {
			continue
		}
		if !portMatches(rule.Port, portNum) {
			continue
		}
		if !protocolMatches(rule.Protocol, protocol) {
			continue
		}
		out = append(out, rule)
	}
	return out
}

// portMatches 判断规则端口字段是否覆盖指定端口（支持单端口与端口范围）
func portMatches(rulePort string, portNum int) bool {
	rulePort = strings.TrimSpace(rulePort)
	if strings.Compare(rulePort, ``) == 0 {
		return false
	}
	// 兼容 "80/tcp" / "80,443" 等形式
	rulePort = strings.ReplaceAll(rulePort, ` `, ``)
	normalized := strings.NewReplacer(`,`, ` `, `/`, ` `).Replace(rulePort)
	for _, item := range strings.Fields(normalized) {
		if strings.Contains(item, `-`) {
			parts := strings.SplitN(item, `-`, 2)
			if len(parts) < 2 {
				continue
			}
			start, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
			end, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
			if err1 == nil && err2 == nil && portNum >= start && portNum <= end {
				return true
			}
			continue
		}
		if value, err := strconv.Atoi(strings.TrimSpace(item)); err == nil && value == portNum {
			return true
		}
	}
	return false
}

// protocolMatches 判断规则协议是否匹配（规则协议为空 / any 视为匹配全部）
func protocolMatches(ruleProtocol, protocol string) bool {
	ruleProtocol = strings.ToLower(strings.TrimSpace(ruleProtocol))
	if strings.Compare(ruleProtocol, ``) == 0 || strings.Compare(ruleProtocol, `any`) == 0 || strings.Compare(ruleProtocol, `all`) == 0 {
		return true
	}
	if strings.Compare(protocol, ``) == 0 {
		return true
	}
	return strings.Compare(ruleProtocol, protocol) == 0
}
