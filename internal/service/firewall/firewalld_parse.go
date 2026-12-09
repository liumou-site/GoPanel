package firewall

import (
	"strconv"
	"strings"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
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
		rule.Source = between(line[idx:], `source address="`)
	}
	if idx := strings.Index(line, `destination address="`); idx >= 0 {
		rule.Dest = between(line[idx:], `destination address="`)
		rule.Direction = string(DirectionOut)
	}
	if idx := strings.Index(line, `port port="`); idx >= 0 {
		rule.Port = between(line[idx:], `port port="`)
	}
	if idx := strings.Index(line, `protocol="`); idx >= 0 {
		rule.Protocol = between(line[idx:], `protocol="`)
	}
	return rule
}

// buildRichRule 组装 firewalld rich rule 文本
func buildRichRule(opt *CreateRuleOption, action string) string {
	parts := []string{`rule`, `family="ipv4"`}
	if strings.Compare(opt.Source, ``) != 0 {
		parts = append(parts, `source address="`+opt.Source+`"`)
	}
	if strings.Compare(opt.Dest, ``) != 0 {
		parts = append(parts, `destination address="`+opt.Dest+`"`)
	}
	if strings.Compare(opt.Port, ``) != 0 {
		proto := opt.Protocol
		if strings.Compare(proto, ``) == 0 {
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
	if strings.Compare(port, ``) == 0 {
		return nil
	}
	return []string{port}
}

// splitPortProto 拆分 "80/tcp" 形式的端口与协议
func splitPortProto(item string) (string, string) {
	port, proto, ok := strings.Cut(item, `/`)
	if ok {
		return proto, port
	}
	return string(ProtocolTCP), port
}

// portProto 组装 "80/tcp" 形式
func portProto(rule *firewalldata.Rule) string {
	proto := rule.Protocol
	if strings.Compare(proto, ``) == 0 {
		proto = string(ProtocolTCP)
	}
	return rule.Port + `/` + proto
}

// between 截取 prefix 与 suffix 之间的内容
func between(s, prefix string) string {
	const suffix = `"`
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

// filterRules 按查询条件过滤规则（各后端共用同一套筛选口径）
func filterRules(rules []*firewalldata.Rule, q *RuleQuery) []*firewalldata.Rule {
	if q == nil {
		return rules
	}
	out := make([]*firewalldata.Rule, 0, len(rules))
	for _, r := range rules {
		if strings.Compare(q.Direction, ``) != 0 && strings.Compare(r.Direction, q.Direction) != 0 {
			continue
		}
		if strings.Compare(q.Action, ``) != 0 && !equalFold(r.Action, q.Action) {
			continue
		}
		if strings.Compare(q.Protocol, ``) != 0 && !equalFold(r.Protocol, q.Protocol) {
			continue
		}
		if !matchPort(r.Port, q.Port) {
			continue
		}
		if strings.Compare(q.Source, ``) != 0 && !containsFold(r.Source, q.Source) {
			continue
		}
		if strings.Compare(q.Keyword, ``) != 0 && !matchKeyword(r, q.Keyword) {
			continue
		}
		out = append(out, r)
	}
	return out
}

// equalFold 忽略大小写与首尾空白的相等判断
func equalFold(value, query string) bool {
	return strings.EqualFold(strings.TrimSpace(value), strings.TrimSpace(query))
}

// containsFold 忽略大小写的包含判断（查询值为空视为命中）
func containsFold(value, query string) bool {
	query = strings.TrimSpace(query)
	if strings.Compare(query, ``) == 0 {
		return true
	}
	return strings.Contains(strings.ToLower(value), strings.ToLower(query))
}

// matchPort 端口筛选：规则的端口字段可能是单端口（80）、列表（80,443）、
// 带协议（80/tcp）或范围（8000:9000 / 8000-9000）。
// 查询值为纯数字时按「等于单端口或落在范围内」判断，否则退化为片段匹配。
func matchPort(port, query string) bool {
	query = strings.TrimSpace(query)
	if strings.Compare(query, ``) == 0 {
		return true
	}
	want, err := strconv.Atoi(query)
	if err != nil {
		return containsFold(port, query)
	}
	for _, part := range strings.FieldsFunc(port, func(r rune) bool {
		return r == ',' || r == '/' || r == ' '
	}) {
		part = strings.TrimSpace(part)
		if strings.Compare(part, ``) == 0 {
			continue
		}
		if lo, hi, ok := splitPortRange(part); ok {
			if want >= lo && want <= hi {
				return true
			}
			continue
		}
		if got, err := strconv.Atoi(part); err == nil && got == want {
			return true
		}
	}
	return false
}

// splitPortRange 解析 a-b / a:b 形式的端口范围，非法范围返回 false
func splitPortRange(part string) (int, int, bool) {
	for _, sep := range []string{`-`, `:`} {
		lo, hi, found := strings.Cut(part, sep)
		if !found {
			continue
		}
		start, err1 := strconv.Atoi(strings.TrimSpace(lo))
		end, err2 := strconv.Atoi(strings.TrimSpace(hi))
		if err1 == nil && err2 == nil && start > 0 && end >= start {
			return start, end, true
		}
	}
	return 0, 0, false
}

// matchKeyword 关键字匹配（端口 / 来源 / 目标 / 原始文本）
func matchKeyword(r *firewalldata.Rule, keyword string) bool {
	keyword = strings.ToLower(strings.TrimSpace(keyword))
	if strings.Compare(keyword, ``) == 0 {
		return true
	}
	for _, field := range []string{r.Port, r.Source, r.Dest, r.Raw, r.Remark} {
		if strings.Contains(strings.ToLower(field), keyword) {
			return true
		}
	}
	return false
}
