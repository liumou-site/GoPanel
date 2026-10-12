package firewall

import (
	"testing"

	firewalldata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/firewall"
)

// TestMatchPort 端口筛选：单端口 / 列表 / 带协议 / 范围 / 片段退化
func TestMatchPort(t *testing.T) {
	cases := []struct {
		name  string
		port  string
		query string
		want  bool
	}{
		{"单端口命中", `80`, `80`, true},
		{"单端口不命中", `80`, `81`, false},
		{"多端口列表命中", `80,443`, `443`, true},
		{"多端口列表不命中", `80,443`, `8080`, false},
		{"带协议后缀命中", `80/tcp`, `80`, true},
		{"冒号范围命中", `8000:9000`, `8080`, true},
		{"横线范围命中", `8000-9000`, `8000`, true},
		{"范围上界命中", `8000-9000`, `9000`, true},
		{"范围外不命中", `8000-9000`, `9001`, false},
		{"范围外下界不命中", `8000-9000`, `7999`, false},
		{"空端口字段不命中", ``, `80`, false},
		{"空查询不过滤", `80`, ``, true},
		{"非数字查询退化为片段匹配", `80/tcp`, `80/t`, true},
	}
	for _, c := range cases {
		if got := matchPort(c.port, c.query); got != c.want {
			t.Errorf("%s：matchPort(%q, %q) = %v，期望 %v", c.name, c.port, c.query, got, c.want)
		}
	}
}

// TestFilterRulesByActionProtocolSource 动作 / 协议 / 来源组合筛选
func TestFilterRulesByActionProtocolSource(t *testing.T) {
	rules := []*firewalldata.Rule{
		{Action: `allow`, Protocol: `tcp`, Port: `22`, Source: `10.0.0.0/8`, Direction: `in`},
		{Action: `allow`, Protocol: `tcp`, Port: `8000:9000`, Source: ``, Direction: `in`},
		{Action: `deny`, Protocol: `tcp`, Port: `23`, Source: `192.168.1.0/24`, Direction: `in`},
		{Action: `deny`, Protocol: `udp`, Port: `53`, Source: ``, Direction: `in`},
		{Action: `reject`, Protocol: `tcp`, Port: `8080`, Source: ``, Direction: `out`},
	}
	cases := []struct {
		name  string
		query *RuleQuery
		want  int
	}{
		{"无条件返回全部", &RuleQuery{}, 5},
		{"按动作 allow", &RuleQuery{Action: `allow`}, 2},
		{"按动作 deny", &RuleQuery{Action: `deny`}, 2},
		{"动作大小写不敏感", &RuleQuery{Action: `ALLOW`}, 2},
		{"按协议 udp", &RuleQuery{Protocol: `udp`}, 1},
		{"按端口命中范围", &RuleQuery{Port: `8080`}, 2},
		{"按端口精确", &RuleQuery{Port: `23`}, 1},
		{"按来源片段", &RuleQuery{Source: `192.168`}, 1},
		{"按来源 CIDR", &RuleQuery{Source: `10.0.0.0/8`}, 1},
		{"按方向 out", &RuleQuery{Direction: `out`}, 1},
		{"动作 + 协议组合", &RuleQuery{Action: `deny`, Protocol: `tcp`}, 1},
		{"动作 + 端口组合无结果", &RuleQuery{Action: `allow`, Port: `23`}, 0},
	}
	for _, c := range cases {
		if got := len(filterRules(rules, c.query)); got != c.want {
			t.Errorf("%s：过滤后 %d 条，期望 %d 条", c.name, got, c.want)
		}
	}
}

// TestFilterRulesNilQuery 不传查询条件时原样返回（各后端 List 的既有约定）
func TestFilterRulesNilQuery(t *testing.T) {
	rules := []*firewalldata.Rule{{Action: `allow`}, {Action: `deny`}}
	if got := filterRules(rules, nil); len(got) != len(rules) {
		t.Fatalf("nil 查询应原样返回 %d 条，实际 %d 条", len(rules), len(got))
	}
}
