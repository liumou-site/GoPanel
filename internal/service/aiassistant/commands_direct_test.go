package aiassistant

import (
	"strings"
	"testing"

	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
)

// TestExecuteDirect 直控模式：免逐条审批直接执行，凭证一次性防止重复执行。
func TestExecuteDirect(t *testing.T) {
	svc := NewService()
	sugg := signApprovals(`admin`, []rawCommand{{Cmd: `echo gopanel-direct-ok`, Risk: `low`}})
	if len(sugg) != 1 {
		t.Fatalf("签发凭证异常: %d", len(sugg))
	}
	result := svc.ExecuteDirect(`admin`, &aidata.ExecuteCommandRequest{
		ApprovalID: sugg[0].ApprovalID, Cmd: sugg[0].Cmd,
	}, AuditMeta{})
	if !result.OK || !strings.Contains(result.Output, `gopanel-direct-ok`) {
		t.Fatalf("直控执行异常: %+v", result)
	}
	// 凭证一次性：重复执行必须被拒绝，防止同一命令跑两遍
	again := svc.ExecuteDirect(`admin`, &aidata.ExecuteCommandRequest{
		ApprovalID: sugg[0].ApprovalID, Cmd: sugg[0].Cmd,
	}, AuditMeta{})
	if !again.Blocked {
		t.Fatalf("同一凭证重复执行应被拒绝: %+v", again)
	}
}

// TestExecuteDirectBlocksDanger 直控不豁免危险命令守卫。
func TestExecuteDirectBlocksDanger(t *testing.T) {
	svc := NewService()
	sugg := signApprovals(`admin`, []rawCommand{{Cmd: `rm -rf /`, Risk: `high`}})
	result := svc.ExecuteDirect(`admin`, &aidata.ExecuteCommandRequest{
		ApprovalID: sugg[0].ApprovalID, Cmd: `rm -rf /`,
	}, AuditMeta{})
	if !result.Blocked {
		t.Fatalf("危险命令应被拦截: %+v", result)
	}
}

// TestExecuteDirectInvalidApproval 直控也必须消费有效凭证。
func TestExecuteDirectInvalidApproval(t *testing.T) {
	svc := NewService()
	result := svc.ExecuteDirect(`admin`, &aidata.ExecuteCommandRequest{
		ApprovalID: `not-exists`, Cmd: `echo hi`,
	}, AuditMeta{})
	if !result.Blocked || !strings.Contains(result.Message, `审批凭证无效`) {
		t.Fatalf("无效凭证应被拒绝: %+v", result)
	}
}
