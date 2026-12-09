// firewalld_zones.go 解析 `firewall-cmd --list-all-zones` 输出。
//
// List（单区域、按维度查询）与持久化/运行时对比（status.go）都要用同一套解析，
// 因此独立成文件：前者只看一个区域，后者一次读全部区域。
package firewall

import (
	"strings"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
)

// parseFirewalldZones 解析 `firewall-cmd --list-all-zones` 的输出为统一规则模型。
//
// 输出按区域成块，每块形如：
//
//	public (active)
//	  target: default
//	  interfaces: eth0
//	  sources:
//	  services: ssh
//	  ports: 80/tcp 443/tcp
//	  rich rules:
//		rule family="ipv4" source address="10.0.0.0/8" port port="22" protocol="tcp" accept
//
// permanent 标记这份规则来自哪个口径：true = 带 --permanent 读到的持久化配置，
// false = 当前运行时规则；两者比对即可看出「配了但还没生效」。
func parseFirewalldZones(out string, permanent bool) []*firewalldata.Rule {
	rules := make([]*firewalldata.Rule, 0, 16)
	zone := ``
	rejected := map[string]bool{}
	// rich rules 的值在后续缩进行里（`rich rules:` 之后每条规则独占一行），
	// 用 collecting 标记「当前正在收集 rich rules」
	collecting := false
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(raw)
		if strings.Compare(line, ``) == 0 {
			continue
		}
		// rich rules 的续行条目：以 `rule ` 开头的规则文本（可能含引号内的 `:`）
		if collecting && strings.HasPrefix(line, `rule `) {
			rich, rejectKeys := zoneRichRules(zone, line, permanent)
			rules = append(rules, rich...)
			rejected = mergeRejectKeys(rejected, rejectKeys)
			continue
		}
		// 区域头：`public (active)` / `public`（无「字段: 值」结构）
		if !strings.Contains(line, `:`) {
			zone = zoneName(line)
			rejected = map[string]bool{}
			collecting = false
			continue
		}
		key, value := splitZoneField(line)
		if strings.Compare(zone, ``) == 0 {
			continue
		}
		switch key {
		case `ports`:
			collecting = false
			rules = append(rules, zonePortRules(zone, value, permanent, rejected)...)
		case `sources`:
			collecting = false
			rules = append(rules, zoneSourceRules(zone, value, permanent)...)
		case `rich rules`:
			// 值可能紧跟冒号，也可能在后续缩进行
			collecting = strings.Compare(value, ``) == 0
			if strings.Compare(value, ``) == 0 {
				continue
			}
			rich, rejectKeys := zoneRichRules(zone, value, permanent)
			rules = append(rules, rich...)
			rejected = mergeRejectKeys(rejected, rejectKeys)
		default:
			collecting = false
		}
	}
	return rules
}

// mergeRejectKeys 把新发现的拒绝键并入已收集集合。
func mergeRejectKeys(set map[string]bool, keys []string) map[string]bool {
	for _, k := range keys {
		set[k] = true
	}
	return set
}

// zoneName 从区域头取出区域名（去掉 (active) / (inactive) 后缀）。
func zoneName(line string) string {
	line = strings.TrimSuffix(strings.TrimSpace(line), `(active)`)
	line = strings.TrimSuffix(strings.TrimSpace(line), `(inactive)`)
	return strings.TrimSpace(line)
}

// splitZoneField 拆分 `ports: 80/tcp` 形式的字段行。
func splitZoneField(line string) (key, value string) {
	idx := strings.Index(line, `:`)
	if idx < 0 {
		return ``, ``
	}
	return strings.TrimSpace(line[:idx]), strings.TrimSpace(line[idx+1:])
}

// zonePortRules 区域端口放行规则（`ports: 80/tcp`）。
// 同一端口已被 richer 的拒绝规则覆盖时跳过，与 firewalld 的匹配优先级一致。
func zonePortRules(zone, value string, permanent bool, rejected map[string]bool) []*firewalldata.Rule {
	out := make([]*firewalldata.Rule, 0, 4)
	for _, item := range strings.Fields(value) {
		proto, port := splitPortProto(item)
		if rejected[proto+`/`+port] {
			continue
		}
		out = append(out, firewalldRule(zone, permanent, &firewalldata.Rule{
			ID:        zone + `|` + item,
			Action:    string(ActionAllow),
			Direction: string(DirectionIn),
			Protocol:  proto,
			Port:      port,
			Raw:       item,
		}))
	}
	return out
}

// zoneSourceRules 区域来源放行规则（`sources: 10.0.0.0/8`）。
func zoneSourceRules(zone, value string, permanent bool) []*firewalldata.Rule {
	out := make([]*firewalldata.Rule, 0, 4)
	for _, src := range strings.Fields(value) {
		out = append(out, firewalldRule(zone, permanent, &firewalldata.Rule{
			ID:        zone + `|src|` + src,
			Action:    string(ActionAllow),
			Direction: string(DirectionIn),
			Source:    src,
			Raw:       src,
		}))
	}
	return out
}

// zoneRichRules 区域 rich rule（`rich rules:` 下的多条规则）。
// 返回值第二项是被拒绝规则覆盖的「协议/端口」键，供端口规则去重。
func zoneRichRules(zone, value string, permanent bool) ([]*firewalldata.Rule, []string) {
	out := make([]*firewalldata.Rule, 0, 4)
	rejected := make([]string, 0, 2)
	for _, item := range strings.Split(value, `\n`) {
		rule := parseRichRuleText(zone, strings.TrimSpace(item))
		if rule == nil {
			continue
		}
		if strings.Compare(rule.Action, string(ActionAllow)) != 0 {
			rejected = append(rejected, rule.Protocol+`/`+rule.Port)
		}
		out = append(out, firewalldRule(zone, permanent, rule))
	}
	return out, rejected
}

// firewalldRule 补全 firewalld 规则公共字段（实现标识、区域与持久化标记）。
func firewalldRule(zone string, permanent bool, rule *firewalldata.Rule) *firewalldata.Rule {
	rule.Backend = string(BackendFirewalld)
	rule.Zone = zone
	rule.Permanent = permanent
	return rule
}

// parseRichRuleText 解析 rich rule 文本（不依赖 backend 实例，供多处复用）。
func parseRichRuleText(zone, line string) *firewalldata.Rule {
	return (&firewalldBackend{}).parseRichRule(zone, line)
}
