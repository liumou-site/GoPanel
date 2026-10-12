package firewall

import (
	"fmt"
	"strings"

	firewalldata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/firewall"
)

// applyNftExpr 从 nft 表达式中提取端口、协议、地址与动作
func applyNftExpr(rule *firewalldata.Rule, exprs []interface{}) {
	for _, expr := range exprs {
		m, ok := expr.(map[string]interface{})
		if !ok {
			continue
		}
		for key, val := range m {
			switch key {
			case `match`:
				applyNftMatch(rule, val)
			case `accept`:
				rule.Action = string(ActionAllow)
			case `drop`:
				rule.Action = string(ActionDeny)
			case `reject`:
				rule.Action = string(ActionReject)
			}
		}
	}
}

// applyNftMatch 解析 match 表达式中的左右操作数。
// nft JSON 结构：{"match":{"op":"==","left":{...payload...},"right":22 | {"set":[...]} | {"prefix":{"addr":"..."}}}}
func applyNftMatch(rule *firewalldata.Rule, val interface{}) {
	obj, ok := val.(map[string]interface{})
	if !ok {
		return
	}
	left, _ := obj[`left`].(map[string]interface{})
	if left == nil {
		return
	}
	payload, _ := left[`payload`].(map[string]interface{})
	if payload == nil {
		return
	}
	field, _ := payload[`field`].(string)
	value := nftOperand(obj[`right`])
	switch field {
	case `dport`:
		rule.Port = value
	case `sport`:
		rule.Port = value
	case `saddr`:
		rule.Source = value
	case `daddr`:
		rule.Dest = value
		rule.Direction = string(DirectionOut)
	}
}

// nftOperand 取出 match 右操作数的文本值。
// nft JSON 中右值可能是标量（22）、集合（{"set":[...]}）或前缀（{"prefix":{"addr":"..."}}）。
func nftOperand(right interface{}) string {
	switch v := right.(type) {
	case nil:
		return ``
	case string:
		return v
	case float64:
		return strings.TrimSuffix(fmt.Sprintf(`%v`, v), `.0`)
	case map[string]interface{}:
		if set, ok := v[`set`]; ok {
			return strings.Trim(strings.Trim(fmt.Sprintf(`%v`, set), `[]`), ` `)
		}
		if prefix, ok := v[`prefix`].(map[string]interface{}); ok {
			if addr, ok := prefix[`addr`].(string); ok {
				return addr
			}
		}
		return fmt.Sprintf(`%v`, v)
	default:
		return fmt.Sprintf(`%v`, v)
	}
}

// nftRuleText 生成规则的原始文本摘要
func nftRuleText(r *nftRule) string {
	return fmt.Sprintf(`%s %s %s handle %d`, r.Family, r.Table, r.Chain, r.Handle)
}
