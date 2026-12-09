package bastion

import (
	"strings"
	"testing"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	cmdrepo "cnb.cool/liumou178/GoPanel/internal/repository/bastioncommand"
)

func TestCommandRuleSeedDefaultsDisabled(t *testing.T) {
	newBastionTestDB(t)
	CommandRuleSeed()
	rows, err := CommandRuleList()
	if err != nil {
		t.Fatalf("读取规则失败: %v", err)
	}
	if len(rows) == 0 {
		t.Fatal("首次播种后应有预置规则")
	}
	for _, r := range rows {
		if !r.Builtin {
			t.Fatalf("播种的规则应为预置项: %#v", r)
		}
		if r.Enable {
			t.Fatalf("预置规则默认应禁用: %q", r.Cmd)
		}
	}
	// 重复播种不应产生重复行
	CommandRuleSeed()
	again, _ := CommandRuleList()
	if len(again) != len(rows) {
		t.Fatalf("重复播种产生了重复规则: %d -> %d", len(rows), len(again))
	}
}

func TestCommandRuleSaveAndToggle(t *testing.T) {
	newBastionTestDB(t)
	rule, err := CommandRuleSave(&bastiondata.CommandRule{Cmd: "  rm -rf  ", Remark: "删库"})
	if err != nil {
		t.Fatalf("保存规则失败: %v", err)
	}
	if strings.Compare(rule.Cmd, "rm -rf") != 0 || !rule.Enable || rule.Builtin {
		t.Fatalf("规则规范化不正确: %#v", rule)
	}
	if err := CommandRuleToggle(rule.Id, false); err != nil {
		t.Fatalf("停用规则失败: %v", err)
	}
	rows, _ := CommandRuleList()
	if len(rows) != 1 || rows[0].Enable {
		t.Fatalf("停用未生效: %#v", rows)
	}
}

func TestCommandRuleSaveRejectsBadInput(t *testing.T) {
	newBastionTestDB(t)
	if _, err := CommandRuleSave(&bastiondata.CommandRule{Cmd: "  "}); err == nil {
		t.Fatal("空命令应被拒绝")
	}
	if _, err := CommandRuleSave(&bastiondata.CommandRule{Cmd: "([", Match: bastiondata.MatchRegex}); err == nil {
		t.Fatal("非法正则应被拒绝")
	}
}

func TestCommandRuleDeleteBuiltinRejected(t *testing.T) {
	newBastionTestDB(t)
	CommandRuleSeed()
	rows, _ := CommandRuleList()
	if len(rows) == 0 {
		t.Fatal("应有预置规则")
	}
	if err := CommandRuleDelete(rows[0].Id); err != ErrBuiltinRuleReadonly {
		t.Fatalf("删除预置规则应被拒绝: %v", err)
	}
}

func TestCommandHitListFilters(t *testing.T) {
	newBastionTestDB(t)
	live := openTestSession(t, NewSessionService())
	g := NewCommandGuard(live)
	blocked := true
	// 直接同步写两条记录（绕过审计队列，便于断言）
	for _, item := range []auditEntry{
		{line: "ls -l", kind: auditEntered},
		{line: "rm -rf /", kind: auditBlocked, ruleId: 1, ruleCmd: "rm -rf"},
	} {
		if err := cmdrepo.New().CreateHit(g.hitModel(item)); err != nil {
			t.Fatalf("写入审计失败: %v", err)
		}
	}
	all, total, err := CommandHitList(&bastiondata.CommandQuery{})
	if err != nil || total != 2 {
		t.Fatalf("应查出 2 条: total=%d err=%v", total, err)
	}
	if strings.Compare(all[0].Command, "rm -rf /") != 0 {
		t.Fatalf("应按时间倒序返回: %#v", all[0])
	}
	only, total, err := CommandHitList(&bastiondata.CommandQuery{Blocked: &blocked})
	if err != nil || total != 1 || strings.Compare(only[0].Command, "rm -rf /") != 0 {
		t.Fatalf("拦截过滤不正确: total=%d err=%v", total, err)
	}
	bySession, err := CommandHitBySession(live.SessionID)
	if err != nil || len(bySession) != 2 {
		t.Fatalf("会话内命令流水不正确: %d err=%v", len(bySession), err)
	}
}
