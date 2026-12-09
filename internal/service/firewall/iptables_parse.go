// iptables_parse.go iptables 单条规则解析与字段/动作映射。
//
// iptables-save 的结构还原见 iptables_save.go；本文件负责把
// `-A <链> ...` 这行文本翻译成面板统一规则模型的各个字段。
package firewall

import (
	"strconv"
	"strings"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
)

// parseIptablesRuleset 把 iptables-save 输出解析成统一的规则列表。
//
// 逐表、逐链、逐条展开，无论属于哪个表/链一律保留（端口转发自 socat 方案
// 起不再往 nat 表写任何规则，旧版专用链排除逻辑随之移除）。
func parseIptablesRuleset(out string) []*firewalldata.Rule {
	rules := make([]*firewalldata.Rule, 0, 32)
	for _, table := range parseIptablesSave(out) {
		for _, chain := range table.Chains {
			for idx, line := range chain.Rules {
				rule := parseIptablesRule(table.Name, chain.Name, idx+1, line)
				if rule == nil {
					continue
				}
				rules = append(rules, rule)
			}
		}
	}
	return rules
}

// parseIptablesRule 解析单条规则（`-A 链名 ...`）为统一规则模型。
func parseIptablesRule(table, chain string, number int, line string) *firewalldata.Rule {
	args := strings.Fields(line)
	if len(args) < 4 || strings.Compare(args[0], `-A`) != 0 {
		return nil
	}
	rule := &firewalldata.Rule{
		ID:        iptablesID(table, chain, number),
		Backend:   string(BackendIptables),
		Zone:      iptablesZone(table, chain),
		Direction: iptablesDirection(chain),
		Raw:       line,
	}
	for i := 2; i < len(args); i++ {
		key := args[i]
		value := func() string {
			if i+1 < len(args) {
				return args[i+1]
			}
			return ``
		}
		switch key {
		case `-p`:
			proto := strings.ToLower(value())
			if strings.Compare(proto, ``) != 0 && !strings.EqualFold(proto, `all`) {
				rule.Protocol = proto
			}
			i++
		case `-s`:
			if !isAnyAddress(value()) {
				rule.Source = value()
			}
			i++
		case `-d`:
			if !isAnyAddress(value()) {
				rule.Dest = value()
			}
			i++
		case `-i`, `-o`, `-m`:
			i++ // 入口/出口网卡与匹配模块名：不影响访问控制语义，跳过其参数
		case `!`:
			// 取反标记：其后的条件仍是本条的匹配条件，照常解析
		case `-f`:
			// 分片匹配，无参数
		case `-j`, `--jump`:
			target := value()
			if action := iptablesAction(target); strings.Compare(action, ``) != 0 {
				rule.Action = action
			}
			// 目标（含自定义链、MASQUERADE、LOG 等非终结动作）一律保留，
			// 「这条规则要做什么」必须看得见，哪怕它不产生放行/拒绝。
			rule.Target = target
			i++
		case `--dport`, `--dports`:
			rule.Port = value()
			i++
		case `--sport`, `--sports`:
			if strings.Compare(rule.Port, ``) == 0 {
				rule.Port = value()
			}
			i++
		case `--to-destination`, `--to-ports`:
			// DNAT / REDIRECT 的转发目标：不塞进「目标」列（那是 -d 的匹配条件），
			// 原文里已经完整可见，这里只需保证参数不干扰后续字段解析
			i++
		case `--comment`:
			// 注释以引号包裹（可能含空格），从原文中取引号内文本
			rule.Remark = iptablesComment(line)
			i++
		}
	}
	if strings.Compare(rule.Target, ``) == 0 {
		// 没有 -j 目标的规则（仅匹配/计数，如 -m limit 限速）不属于访问控制规则
		return nil
	}
	return rule
}

// iptablesComment 从规则原文中提取 --comment "..." 的内容（无引号时取到行尾）。
func iptablesComment(line string) string {
	idx := strings.Index(line, `--comment `)
	if idx < 0 {
		return ``
	}
	rest := strings.TrimSpace(line[idx+len(`--comment `):])
	if strings.HasPrefix(rest, `"`) {
		if end := strings.Index(rest[1:], `"`); end >= 0 {
			return rest[1 : end+1]
		}
		return strings.Trim(rest, `"`)
	}
	return strings.Fields(rest)[0]
}

// iptablesID 规则标识：表|链|序号（序号 0 表示链默认策略）
func iptablesID(table, chain string, number int) string {
	return table + `|` + chain + `|` + strconv.Itoa(number)
}

// iptablesZone 区域/表链展示文本
func iptablesZone(table, chain string) string {
	return table + `/` + chain
}

// iptablesDirection 由链名推断方向：
// 入站 INPUT / PREROUTING，出站 OUTPUT / POSTROUTING，转发 FORWARD 不推定方向。
func iptablesDirection(chain string) string {
	switch strings.ToUpper(chain) {
	case `INPUT`, `PREROUTING`:
		return string(DirectionIn)
	case `OUTPUT`, `POSTROUTING`:
		return string(DirectionOut)
	default:
		return ``
	}
}

// isAnyAddress 判断地址是否为「任意」（0.0.0.0/0 或 0::/0）
func isAnyAddress(addr string) bool {
	return strings.Compare(addr, `0.0.0.0/0`) == 0 || strings.Compare(addr, `0::/0`) == 0 || strings.Compare(addr, `anywhere`) == 0
}

// iptablesAction 目标 → 统一动作（非放行/拒绝的目标返回空，如自定义链、MASQUERADE）。
func iptablesAction(target string) string {
	switch strings.ToUpper(target) {
	case `ACCEPT`:
		return string(ActionAllow)
	case `DROP`:
		return string(ActionDeny)
	case `REJECT`:
		return string(ActionReject)
	default:
		return ``
	}
}
