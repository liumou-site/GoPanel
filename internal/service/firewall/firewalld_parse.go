package firewall

import (
	"strings"

	firewalldata "cnb.cool/liumou.site/GoPanel/internal/model/firewall"
)

// parseRichRule 解析 firewalld rich rule 文本
func (b *firewalldBackend) parseRichRule(zone, line string) *firewalldata.Rule {
	rule := &firewalldata.Rule{
		ID:        zone + `|rich|` + line,
		Backend:   string(BackendFirewalld),
		Zone:      zone,
		Direction: string(DirectionIn),
		Raw:       line,
		Permanent: true,
	}
	switch {
	case strings.Contains(line, `reject`):
		rule.Action = string(ActionReject)
	case strings.Contains(line, `drop`):
		rule.Action = string(ActionDeny)
	case strings.Contains(line, `accept`):
		rule.Action = string(ActionAllow)
	default:
		return nil
	}
	// rich rule 形如：rule family="ipv4" source address="1.2.3.4" port port="80" protocol="tcp" reject
	if idx := strings.Index(line, `source address="`); idx >= 0 {
		rule.Source = between(line[idx:], `source address="`, `"`)
	}
	if idx := strings.Index(line, `destination address="`); idx >= 0 {
		rule.Dest = between(line[idx:], `destination address="`, `"`)
		rule.Direction = string(DirectionOut)
	}
	if idx := strings.Index(line, `port port="`); idx >= 0 {
		rule.Port = between(line[idx:], `port port="`, `"`)
	}
	if idx := strings.Index(line, `protocol="`); idx >= 0 {
		rule.Protocol = between(line[idx:], `protocol="`, `"`)
	}
	return rule
}

// buildRichRule 组装 firewalld rich rule 文本
func buildRichRule(opt *CreateRuleOption, action string) string {
	parts := []string{`rule`, `family="ipv4"`}
	if opt.Source != `` {
		parts = append(parts, `source address="`+opt.Source+`"`)
	}
	if opt.Dest != `` {
		parts = append(parts, `destination address="`+opt.Dest+`"`)
	}
	if opt.Port != `` {
		proto := opt.Protocol
		if proto == `` {
			proto = string(ProtocolTCP)
		}
		for _, p := range splitPorts(opt.Port) {
			parts = append(parts, `port port="`+p+`" protocol="`+proto+`"`)
		}
	}
	parts = append(parts, action)
	return strings.Join(parts, ` `)
}

// splitPorts 拆分端口或端口范围（8000-8100 原样保留）
func splitPorts(port string) []string {
	port = strings.TrimSpace(port)
	if port == `` {
		return nil
	}
	return []string{port}
}

// splitPortProto 拆分 "80/tcp" 形式的端口与协议
func splitPortProto(item string) (string, string) {
	parts := strings.SplitN(item, `/`, 2)
	if len(parts) == 2 {
		return parts[1], parts[0]
	}
	return string(ProtocolTCP), parts[0]
}

// portProto 组装 "80/tcp" 形式
func portProto(rule *firewalldata.Rule) string {
	proto := rule.Protocol
	if proto == `` {
		proto = string(ProtocolTCP)
	}
	return rule.Port + `/` + proto
}

// between 截取 prefix 与 suffix 之间的内容
func between(s, prefix, suffix string) string {
	i := strings.Index(s, prefix)
	if i < 0 {
		return ``
	}
	s = s[i+len(prefix):]
	j := strings.Index(s, suffix)
	if j < 0 {
		return ``
	}
	return s[:j]
}

// filterRules 按查询条件过滤规则
func filterRules(rules []*firewalldata.Rule, q *RuleQuery) []*firewalldata.Rule {
	if q == nil {
		return rules
	}
	out := make([]*firewalldata.Rule, 0, len(rules))
	for _, r := range rules {
		if q.Direction != `` && r.Direction != q.Direction {
			continue
		}
		if q.Keyword != `` && !matchKeyword(r, q.Keyword) {
			continue
		}
		out = append(out, r)
	}
	return out
}

// matchKeyword 关键字匹配（端口 / 来源 / 目标 / 原始文本）
func matchKeyword(r *firewalldata.Rule, keyword string) bool {
	keyword = strings.ToLower(strings.TrimSpace(keyword))
	if keyword == `` {
		return true
	}
	for _, field := range []string{r.Port, r.Source, r.Dest, r.Raw, r.Remark} {
		if strings.Contains(strings.ToLower(field), keyword) {
			return true
		}
	}
	return false
}
