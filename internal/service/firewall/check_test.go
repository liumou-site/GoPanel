package firewall

import (
	"strings"
	"testing"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
)

// TestCheckRulesDuplicate 完全相同的规则按组报重复。
func TestCheckRulesDuplicate(t *testing.T) {
	rules := []*firewalldata.Rule{
		{Action: "allow", Direction: "in", Protocol: "tcp", Port: "80", Raw: "80/tcp"},
		{Action: "allow", Direction: "in", Protocol: "tcp", Port: "80", Raw: "80/tcp"},
		{Action: "allow", Direction: "in", Protocol: "tcp", Port: "80", Source: "10.0.0.0/8"},
	}
	result := CheckRules(rules)
	issues := issuesOf(result, IssueDuplicate)
	if len(issues) != 1 {
		t.Fatalf("重复问题应为 1 组，实际 %d", len(issues))
	}
	if len(issues[0].Rules) != 2 {
		t.Fatalf("重复组应含 2 条规则，实际 %d", len(issues[0].Rules))
	}
}

// TestCheckRulesWideOpen 放行任意来源：整表都如此时升级为 warning。
func TestCheckRulesWideOpen(t *testing.T) {
	onlyWide := CheckRules([]*firewalldata.Rule{
		{Action: "allow", Direction: "in", Protocol: "tcp", Port: "22"},
		{Action: "allow", Direction: "in", Protocol: "tcp", Port: "80"},
	})
	wide := issuesOf(onlyWide, IssueWideOpen)
	if len(wide) != 1 || strings.Compare(wide[0].Level, "warning") != 0 {
		t.Fatalf("整表宽放行应为 warning，实际 %+v", wide)
	}

	mixed := CheckRules([]*firewalldata.Rule{
		{Action: "allow", Direction: "in", Protocol: "tcp", Port: "22", Source: "10.0.0.0/8"},
		{Action: "allow", Direction: "in", Protocol: "tcp", Port: "80"},
	})
	wide = issuesOf(mixed, IssueWideOpen)
	if len(wide) != 1 || strings.Compare(wide[0].Level, "info") != 0 {
		t.Fatalf("部分宽放行应为 info，实际 %+v", wide)
	}
	// 拒绝规则不算宽放行
	deny := CheckRules([]*firewalldata.Rule{{Action: "deny", Direction: "in", Protocol: "tcp", Port: "23"}})
	if len(issuesOf(deny, IssueWideOpen)) != 0 {
		t.Fatal("拒绝规则不应被判为宽放行")
	}
}

// TestCheckRulesShadowed 被前面的规则完全覆盖的规则永远不生效。
func TestCheckRulesShadowed(t *testing.T) {
	rules := []*firewalldata.Rule{
		{Action: "allow", Direction: "in", Protocol: "tcp"}, // 放行全部 tcp
		{Action: "allow", Direction: "in", Protocol: "tcp", Port: "80"},
		{Action: "allow", Direction: "in", Protocol: "udp", Port: "53"}, // 不受影响
	}
	result := CheckRules(rules)
	shadowed := issuesOf(result, IssueShadowed)
	if len(shadowed) != 1 {
		t.Fatalf("影子规则应为 1 条，实际 %d", len(shadowed))
	}
	if got := shadowed[0].Rules[1].Port; strings.Compare(got, "80") != 0 {
		t.Fatalf("被覆盖规则应为 80，实际 %q", got)
	}
}

// TestCheckRulesShadowedByCIDR 来源网段包含关系决定覆盖。
func TestCheckRulesShadowedByCIDR(t *testing.T) {
	cases := []struct {
		name           string
		earlier, later string
		wantShadowed   bool
	}{
		{"网段覆盖单机", "10.0.0.0/8", "10.1.2.3", true},
		{"单机不覆盖网段", "10.1.2.3", "10.0.0.0/8", false},
		{"反向不覆盖", "10.0.0.0/24", "10.1.0.0/24", false},
		{"相同网段重复", "10.0.0.0/24", "10.0.0.0/24", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rules := []*firewalldata.Rule{
				{Action: "deny", Direction: "in", Protocol: "tcp", Port: "22", Source: c.earlier},
				{Action: "allow", Direction: "in", Protocol: "tcp", Port: "22", Source: c.later},
			}
			result := CheckRules(rules)
			got := len(issuesOf(result, IssueShadowed)) > 0
			// 两条规则条件完全一致时同样会被判为重复，这里只看影子结论
			if got != c.wantShadowed {
				t.Fatalf("影子判定 = %v, 期望 %v（issues=%+v）", got, c.wantShadowed, result.Issues)
			}
		})
	}
}

// TestCheckRulesPortRange 端口范围包含关系。
func TestCheckRulesPortRange(t *testing.T) {
	rules := []*firewalldata.Rule{
		{Action: "allow", Direction: "in", Protocol: "tcp", Port: "8000-9000"},
		{Action: "allow", Direction: "in", Protocol: "tcp", Port: "8080"},
	}
	if len(issuesOf(CheckRules(rules), IssueShadowed)) != 1 {
		t.Fatal("范围覆盖单端口应判为影子规则")
	}
	reversed := []*firewalldata.Rule{
		{Action: "allow", Direction: "in", Protocol: "tcp", Port: "8080"},
		{Action: "allow", Direction: "in", Protocol: "tcp", Port: "8000-9000"},
	}
	if len(issuesOf(CheckRules(reversed), IssueShadowed)) != 0 {
		t.Fatal("单端口不应覆盖范围")
	}

}

// TestCheckRulesDirectionIsolation 不同方向互不影响，方向缺失时不做影子判定。
func TestCheckRulesDirectionIsolation(t *testing.T) {
	rules := []*firewalldata.Rule{
		{Action: "allow", Direction: "in", Protocol: "tcp", Source: "10.0.0.0/8"},
		{Action: "allow", Direction: "out", Protocol: "tcp", Source: "10.1.1.1"},
	}
	if len(issuesOf(CheckRules(rules), IssueShadowed)) != 0 {
		t.Fatal("不同方向不应互相覆盖")
	}
	unknown := []*firewalldata.Rule{
		{Action: "allow", Protocol: "tcp"},
		{Action: "allow", Protocol: "tcp", Port: "80"},
	}
	if len(issuesOf(CheckRules(unknown), IssueShadowed)) != 0 {
		t.Fatal("方向未知时不应做影子判定")
	}
}

// TestCheckRulesHealthy 无规则或规则干净时不报问题。
func TestCheckRulesHealthy(t *testing.T) {
	empty := CheckRules(nil)
	if !empty.Healthy || empty.Total != 0 || len(empty.Issues) != 0 {
		t.Fatalf("空列表应视为健康：%+v", empty)
	}
	clean := CheckRules([]*firewalldata.Rule{
		{Action: "allow", Direction: "in", Protocol: "tcp", Port: "22", Source: "10.0.0.0/8", ID: "1"},
		{Action: "deny", Direction: "in", Protocol: "tcp", Port: "3306", Source: "0.0.0.0/0", ID: "2"},
	})
	if !clean.Healthy {
		t.Fatalf("干净规则不应报问题：%+v", clean.Issues)
	}
}

// TestCheckRulesOrder warning 排在 info 之前。
func TestCheckRulesOrder(t *testing.T) {
	rules := []*firewalldata.Rule{
		{Action: "allow", Direction: "in", Protocol: "tcp", Port: "22", Source: "10.0.0.0/8"},
		{Action: "allow", Direction: "in", Protocol: "tcp", Port: "80"},
		{Action: "allow", Direction: "in", Protocol: "tcp", Port: "80"},
	}
	issues := CheckRules(rules).Issues
	if len(issues) < 2 {
		t.Fatalf("应同时有重复与宽放行问题，实际 %+v", issues)
	}
	if strings.Compare(issues[0].Level, "warning") != 0 || strings.Compare(issues[len(issues)-1].Level, "info") != 0 {
		t.Fatalf("warning 应排在 info 之前：%+v", issues[0])
	}
}

// issuesOf 取指定类型的问题。
func issuesOf(result *firewalldata.RuleCheckResult, code string) []*firewalldata.RuleIssue {
	out := make([]*firewalldata.RuleIssue, 0, 1)
	for _, issue := range result.Issues {
		if strings.Compare(issue.Code, code) == 0 {
			out = append(out, issue)
		}
	}
	return out
}
