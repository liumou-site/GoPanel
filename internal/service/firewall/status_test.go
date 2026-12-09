package firewall

import (
	"strings"
	"testing"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
)

// TestCapBitSet 权限位解析：CapEff 十六进制位图的按位判断。
func TestCapBitSet(t *testing.T) {
	cases := []struct {
		name string
		hex  string
		bit  int
		want bool
	}{
		// 0x1000 = 第 12 位（CAP_NET_ADMIN）置位
		{name: `仅 CAP_NET_ADMIN`, hex: `0000000000001000`, bit: capNetAdmin, want: true},
		{name: `仅 CAP_NET_ADMIN`, hex: `0000000000001000`, bit: capSysAdmin, want: false},
		// 0x200000 = 第 21 位（CAP_SYS_ADMIN）
		{name: `仅 CAP_SYS_ADMIN`, hex: `0000000000200000`, bit: capSysAdmin, want: true},
		{name: `两者都有`, hex: `0000000000201000`, bit: capNetAdmin, want: true},
		{name: `两者都有`, hex: `0000000000201000`, bit: capSysAdmin, want: true},
		{name: `全零`, hex: `0000000000000000`, bit: capNetAdmin, want: false},
		{name: `大写十六进制`, hex: `000000000000F000`, bit: capNetAdmin, want: true},
		{name: `空串不误判`, hex: ``, bit: capNetAdmin, want: false},
		{name: `超短位图不越界`, hex: `1f`, bit: capSysAdmin, want: false},
		{name: `非十六进制字符不误判`, hex: `zz`, bit: 0, want: false},
	}
	for _, c := range cases {
		if got := capBitSet(c.hex, c.bit); got != c.want {
			t.Errorf("%s: CapEff=%s bit=%d → %v, want %v", c.name, c.hex, c.bit, got, c.want)
		}
	}
}

// TestRuleStatusActive 已生效：能读到运行时规则，且状态正常。
func TestRuleStatusActive(t *testing.T) {
	svc := &firewalldata.Status{Backend: `iptables`, Enabled: true, Supported: true}
	r := &firewalldata.Rule{Action: `allow`, Direction: `in`, Protocol: `tcp`, Port: `80`}
	got := ruleStatus(svc, r, nil, []*firewalldata.Rule{r})
	if strings.Compare(got.Status, firewalldata.RuleActive) != 0 {
		t.Fatalf("状态应为 active，实际 %q（%s）", got.Status, got.Note)
	}
}

// TestRuleStatusServiceOff 防火墙没启用：规则再完整也不生效。
func TestRuleStatusServiceOff(t *testing.T) {
	svc := &firewalldata.Status{Backend: `ufw`, Enabled: false, Supported: true}
	r := &firewalldata.Rule{Action: `allow`, Direction: `in`, Protocol: `tcp`, Port: `80`}
	got := ruleStatus(svc, r, nil, []*firewalldata.Rule{r})
	if strings.Compare(got.Status, firewalldata.RuleConfigured) != 0 {
		t.Fatalf("未启用时应为 configured，实际 %q", got.Status)
	}
	if strings.Compare(got.Note, noteServiceOff) != 0 {
		t.Fatalf("说明应指出服务未启用，实际 %q", got.Note)
	}
}

// TestRuleStatusPersistedOnly 只写了配置、运行时还没有 → 已配置未生效。
func TestRuleStatusPersistedOnly(t *testing.T) {
	svc := &firewalldata.Status{Backend: `iptables`, Enabled: true, Supported: true}
	inConfig := &firewalldata.Rule{Action: `allow`, Direction: `in`, Protocol: `tcp`, Port: `8080`}
	other := &firewalldata.Rule{Action: `deny`, Direction: `in`, Protocol: `tcp`, Port: `23`}

	got := ruleStatus(svc, inConfig, []*firewalldata.Rule{inConfig}, []*firewalldata.Rule{other})
	if strings.Compare(got.Status, firewalldata.RuleConfigured) != 0 {
		t.Fatalf("仅在配置里时应为 configured，实际 %q", got.Status)
	}
	if strings.Compare(got.Note, notePermanentOnly) != 0 {
		t.Fatalf("说明应指出运行时未生效，实际 %q", got.Note)
	}

	// 两份清单都读不到时不臆判「未生效」（无法区分是没读到还是没有）
	if s := ruleStatus(svc, inConfig, nil, nil); strings.Compare(s.Status, firewalldata.RuleActive) != 0 {
		t.Fatalf("读不到配置时不应判为未生效，实际 %q", s.Status)
	}
}

// TestRuleStatusMatchesByFingerprint 配置与运行时比对按语义指纹，忽略呈现差异。
func TestRuleStatusMatchesByFingerprint(t *testing.T) {
	svc := &firewalldata.Status{Backend: `iptables`, Enabled: true, Supported: true}
	// 同一规则在两份清单里 ID / Raw 不同（序号与文本呈现），匹配条件一致
	runtime := &firewalldata.Rule{ID: `filter|INPUT|1`, Action: `allow`, Direction: `in`, Protocol: `tcp`, Port: `80`, Raw: `-A INPUT -p tcp --dport 80 -j ACCEPT`}
	saved := &firewalldata.Rule{ID: `filter|INPUT|2`, Action: `allow`, Direction: `in`, Protocol: `tcp`, Port: `80`, Raw: `-A INPUT -p tcp -m tcp --dport 80 -j ACCEPT`}
	got := ruleStatus(svc, saved, []*firewalldata.Rule{saved}, []*firewalldata.Rule{runtime})
	if strings.Compare(got.Status, firewalldata.RuleActive) != 0 {
		t.Fatalf("同一规则应判为已生效，实际 %q（%s）", got.Status, got.Note)
	}
}

// TestApplyRuleStatus 列表整体补全状态。
func TestApplyRuleStatus(t *testing.T) {
	svc := &firewalldata.Status{Backend: `iptables`, Enabled: true, Supported: true}
	rules := []*firewalldata.Rule{
		{Action: `allow`, Direction: `in`, Protocol: `tcp`, Port: `22`},
		{Action: `allow`, Direction: `in`, Protocol: `tcp`, Port: `8080`},
	}
	applyRuleStatus(svc, rules, []*firewalldata.Rule{rules[1]}, []*firewalldata.Rule{rules[0]})
	if strings.Compare(rules[0].Status, firewalldata.RuleActive) != 0 {
		t.Fatalf("第 1 条应为 active，实际 %q", rules[0].Status)
	}
	if strings.Compare(rules[1].Status, firewalldata.RuleConfigured) != 0 {
		t.Fatalf("第 2 条应为 configured，实际 %q", rules[1].Status)
	}
	if strings.Compare(rules[1].StatusNote, ``) == 0 {
		t.Fatal("状态说明不应为空")
	}
}

// TestCheckRulesConfiguredOnly 体检：已配置未生效单独成一类问题。
func TestCheckRulesConfiguredOnly(t *testing.T) {
	rules := []*firewalldata.Rule{
		{Action: `allow`, Direction: `in`, Protocol: `tcp`, Port: `22`, Source: `10.0.0.0/8`, Status: firewalldata.RuleActive},
		{Action: `allow`, Direction: `in`, Protocol: `tcp`, Port: `8080`, Source: `10.0.0.0/8`, Status: firewalldata.RuleConfigured},
	}
	issues := issuesOf(CheckRules(rules), IssueConfigured)
	if len(issues) != 1 {
		t.Fatalf("已配置未生效应为 1 个问题，实际 %d", len(issues))
	}
	if strings.Compare(issues[0].Level, `warning`) != 0 {
		t.Fatalf("应为 warning，实际 %q", issues[0].Level)
	}
	if len(issues[0].Rules) != 1 || strings.Compare(issues[0].Rules[0].Port, `8080`) != 0 {
		t.Fatalf("涉及规则应只含未生效那条，实际 %+v", issues[0].Rules)
	}

	// 全部已生效时不应报该类问题
	healthy := []*firewalldata.Rule{{Action: `allow`, Direction: `in`, Protocol: `tcp`, Port: `22`, Status: firewalldata.RuleActive}}
	if got := issuesOf(CheckRules(healthy), IssueConfigured); len(got) != 0 {
		t.Fatalf("无未生效规则时不应报问题，实际 %d", len(got))
	}
}

// TestParseFirewalldZones 解析 --list-all-zones：端口 / 来源 / rich rule 与区域归属。
func TestParseFirewalldZones(t *testing.T) {
	sample := `public (active)
  target: default
  interfaces: eth0
  sources: 10.0.0.0/8
  services: ssh
  ports: 80/tcp 443/tcp
  rich rules:
	rule family="ipv4" source address="192.168.1.0/24" port port="3306" protocol="tcp" accept
trusted
  target: ACCEPT
  sources:
  ports: 9000/tcp
`
	rules := parseFirewalldZones(sample, true)
	byZonePort := map[string]bool{}
	for _, r := range rules {
		byZonePort[r.Zone+`|`+r.Port] = true
		if !r.Permanent {
			t.Fatalf("permanent=true 解析出的规则应标记为持久化：%+v", r)
		}
	}
	for _, want := range []string{`public|80`, `public|443`, `public|3306`, `trusted|9000`} {
		if !byZonePort[want] {
			t.Fatalf("缺少 %s，实际 %+v", want, byZonePort)
		}
	}

	// 运行时口径解析出的规则不标记持久化
	runtime := parseFirewalldZones(sample, false)
	if len(runtime) == 0 || runtime[0].Permanent {
		t.Fatal("permanent=false 解析出的规则不应标记为持久化")
	}
}

// TestParseUfwRules ufw 规则行解析为统一模型。
func TestParseUfwRules(t *testing.T) {
	sample := `Status: active

     To                         Action      From
     --                         ------      ----
[ 1] 22/tcp                     ALLOW IN    Anywhere
[ 2] 80/tcp                     DENY IN     10.0.0.0/8
[ 3] 53/udp                     ALLOW OUT   Anywhere
`
	rules := parseUfwRules(sample)
	if len(rules) != 3 {
		t.Fatalf("应解析出 3 条规则，实际 %d", len(rules))
	}
	if strings.Compare(rules[0].Port, `22`) != 0 || strings.Compare(rules[0].Protocol, `tcp`) != 0 || strings.Compare(rules[0].Action, `allow`) != 0 {
		t.Fatalf("第 1 条解析错误：%+v", rules[0])
	}
	if strings.Compare(rules[1].Source, `10.0.0.0/8`) != 0 {
		t.Fatalf("第 2 条来源解析错误：%+v", rules[1])
	}
	if strings.Compare(rules[2].Direction, string(DirectionOut)) != 0 {
		t.Fatalf("第 3 条应为出站：%+v", rules[2])
	}
}
