package bastion

import (
	"strings"
	"testing"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"
)

func TestCompileRulesContainsAndRegex(t *testing.T) {
	m := CompileRules([]*bastiondata.CommandRule{
		{Id: 1, Cmd: "rm -rf", Match: bastiondata.MatchContains, Enable: true},
		{Id: 2, Cmd: `(?i)drop\s+database`, Match: bastiondata.MatchRegex, Enable: true},
		{Id: 3, Cmd: "reboot", Match: bastiondata.MatchContains, Enable: false},
	})

	if hit := m.Match("sudo rm -rf /tmp/x"); hit == nil || hit.RuleId() != 1 {
		t.Fatalf("子串应命中 rm -rf: %#v", hit)
	}
	if hit := m.Match("DROP   DATABASE prod"); hit == nil || hit.RuleId() != 2 {
		t.Fatalf("正则应命中大小写变体: %#v", hit)
	}
	if hit := m.Match("reboot now"); hit != nil {
		t.Fatalf("禁用的规则不应命中: %#v", hit)
	}
	if hit := m.Match("ls -l"); hit != nil {
		t.Fatalf("普通命令不应命中: %#v", hit)
	}
}

func TestCompileRulesSkipsInvalidRegex(t *testing.T) {
	m := CompileRules([]*bastiondata.CommandRule{
		{Id: 9, Cmd: "([", Match: bastiondata.MatchRegex, Enable: true},
		{Id: 10, Cmd: "mkfs", Match: bastiondata.MatchContains, Enable: true},
	})
	if len(m.rules) != 1 {
		t.Fatalf("非法正则应被跳过，只留 1 条: %d", len(m.rules))
	}
	if hit := m.Match("mkfs.ext4 /dev/sdb"); hit == nil || hit.RuleId() != 10 {
		t.Fatalf("合法规则仍应可命中: %#v", hit)
	}
}

func TestNilMatcherDoesNotMatch(t *testing.T) {
	var m *CommandMatcher
	if hit := m.Match("rm -rf /"); hit != nil {
		t.Fatalf("空匹配器不应命中: %#v", hit)
	}
	if emptyMatcher.Match("rm -rf /") != nil {
		t.Fatal("空表匹配器不应命中")
	}
}

func TestRuleIdOfNil(t *testing.T) {
	var r *compiledRule
	if r.RuleId() != 0 || strings.Compare(r.RuleCmd(), "") != 0 {
		t.Fatal("nil 规则应返回零值")
	}
}
