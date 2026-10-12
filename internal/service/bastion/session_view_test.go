package bastion

import (
	"strings"
	"testing"

	bastiondata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/bastion"
)

func TestNewSessionViewMapping(t *testing.T) {
	m := &bastiondata.Session{
		SessionId:  "s1",
		HostUuid:   "0192d3e4-0000-7000-8000-000000000005",
		HostName:   "web",
		HostAddr:   "10.0.0.1:22",
		Account:    "root",
		Username:   "admin",
		ClientIp:   "127.0.0.1",
		Protocol:   bastiondata.ProtocolSSH,
		Status:     bastiondata.SessionStatusClosed,
		CloseBy:    bastiondata.CloseBySelf,
		ErrMsg:     "boom",
		ReplayPath: "2026-09-22/s1.cast",
		ReplaySize: 512,
		StartAt:    100,
		EndAt:      160,
	}
	view := NewSessionView(m)
	if view == nil {
		t.Fatal("视图不应为空")
	}
	if view.SessionId != "s1" || view.HostName != "web" || view.ClientIP != "127.0.0.1" {
		t.Fatalf("视图字段映射不正确: %+v", view)
	}
	if view.Duration != 60 || !view.HasReplay || view.ReplaySize != 512 {
		t.Fatalf("时长/录制字段不正确: %+v", view)
	}
	if view.Online || view.Monitors != 0 || view.IdleSec != 0 {
		t.Fatalf("离线会话不应带在线字段: %+v", view)
	}
	// 未结束时长为 0，Online 由状态决定
	m.EndAt = 0
	m.Status = bastiondata.SessionStatusOnline
	if got := NewSessionView(m); got.Duration != 0 || !got.Online {
		t.Fatalf("未结束会话判断不正确: %+v", got)
	}
	if NewSessionView(nil) != nil {
		t.Fatal("nil 记录应返回 nil 视图")
	}
}

func TestNewSessionViewsBatch(t *testing.T) {
	rows := []*bastiondata.Session{
		{SessionId: "a", Status: bastiondata.SessionStatusOnline, StartAt: 1},
		{SessionId: "b", Status: bastiondata.SessionStatusClosed, StartAt: 1, EndAt: 2},
	}
	views := NewSessionViews(rows)
	if len(views) != 2 || views[0].SessionId != "a" || views[1].SessionId != "b" {
		t.Fatalf("批量转换不正确: %+v", views)
	}
	if empty := NewSessionViews(nil); empty == nil || len(empty) != 0 {
		t.Fatal("nil 输入应返回空切片而非 nil")
	}
}

func TestNewLiveSessionViewMapping(t *testing.T) {
	live := NewLiveSession("live-1", &SessionOpenInput{
		HostUuid: "0192d3e4-0000-7000-8000-000000000003", HostName: "web", HostAddr: "10.0.0.1:22", Account: "root", Username: "admin",
	})
	live.AddMonitor("k", func([]byte) error { return nil })
	view := NewLiveSessionView(live)
	if view == nil || !view.Online || view.Status != bastiondata.SessionStatusOnline {
		t.Fatalf("在线视图不正确: %+v", view)
	}
	if view.Monitors != 1 {
		t.Fatalf("旁观人数应为 1: %d", view.Monitors)
	}
	if view.SessionId != "live-1" || view.HostAddr != "10.0.0.1:22" {
		t.Fatalf("字段映射不正确: %+v", view)
	}
	if NewLiveSessionView(nil) != nil {
		t.Fatal("nil 会话应返回 nil 视图")
	}
	if views := NewLiveSessionViews([]*LiveSession{live}); len(views) != 1 {
		t.Fatalf("批量转换不正确: %+v", views)
	}
}

func TestTruncateText(t *testing.T) {
	if got := truncateText("abc", 10); got != "abc" {
		t.Fatalf("未超限应原样返回: %q", got)
	}
	if got := truncateText("abcdef", 0); got != "abcdef" {
		t.Fatalf("上限非正应原样返回: %q", got)
	}
	got := truncateText(strings.Repeat("中", 10), 9)
	if len(got) > 9 || !strings.HasPrefix(strings.Repeat("中", 10), got) {
		t.Fatalf("应按字节上限截断且不截断多字节字符: %q (%d)", got, len(got))
	}
	if got := truncateText("", 5); got != `` {
		t.Fatalf("空串应返回空: %q", got)
	}
}

func TestValidTerminalSize(t *testing.T) {
	cases := []struct {
		cols, rows int
		ok         bool
	}{{80, 24, true}, {2, 2, true}, {500, 500, true}, {1, 24, false}, {0, 0, false}, {501, 24, false}}
	for _, c := range cases {
		if got := validTerminalSize(c.cols, c.rows); got != c.ok {
			t.Errorf("validTerminalSize(%d,%d) = %v, 期望 %v", c.cols, c.rows, got, c.ok)
		}
	}
}

func TestSessionCloseStateMark(t *testing.T) {
	st := &sessionCloseState{}
	if st.By != `` {
		t.Fatalf("初始结束方式应为空: %q", st.By)
	}
	st.mark(bastiondata.CloseByAdmin, `被管理员断开`)
	if st.By != bastiondata.CloseByAdmin || st.Err != `被管理员断开` {
		t.Fatalf("结束状态未记录: %+v", st)
	}
	st.mark(bastiondata.CloseBySelf, ``)
	if st.Err != `` {
		t.Fatalf("再次标记应覆盖原因: %+v", st)
	}
}
