package bastion

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// resetOnline 清空在线注册表（旁观票据依赖它判定会话是否在线）。
func resetOnline(t *testing.T) {
	t.Helper()
	onlineSessions.Reset()
	t.Cleanup(func() { onlineSessions.Reset() })
}

func TestIssueMonitorTicketRequiresOnlineSession(t *testing.T) {
	resetOnline(t)
	if _, _, err := IssueMonitorTicket("missing"); !errors.Is(err, ErrSessionOffline) {
		t.Fatalf("离线会话应返回 ErrSessionOffline: %v", err)
	}
	if _, _, err := IssueMonitorTicket(`   `); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("空会话号应返回 ErrInvalidInput: %v", err)
	}
}

func TestMonitorTicketIsSingleUse(t *testing.T) {
	resetOnline(t)
	onlineSessions.Add(NewLiveSession("s1", &SessionOpenInput{HostUuid: "0192d3e4-0000-7000-8000-000000000001"}))

	token, expires, err := IssueMonitorTicket("s1")
	if err != nil {
		t.Fatalf("签发票据失败: %v", err)
	}
	if len(token) != monitorTicketBytes*2 {
		t.Fatalf("票据长度不正确: %q", token)
	}
	if expires <= time.Now().Unix() {
		t.Fatalf("票据应未过期: %d", expires)
	}
	if _, err := ConsumeMonitorTicket("wrong-token"); !errors.Is(err, ErrTicketInvalid) {
		t.Fatalf("未知票据应返回 ErrTicketInvalid: %v", err)
	}
	if _, err := ConsumeMonitorTicket(``); !errors.Is(err, ErrTicketInvalid) {
		t.Fatalf("空票据应返回 ErrTicketInvalid: %v", err)
	}
	sessionID, err := ConsumeMonitorTicket(token)
	if err != nil || strings.Compare(sessionID, "s1") != 0 {
		t.Fatalf("核销票据失败: %q %v", sessionID, err)
	}
	// 单次有效
	if _, err := ConsumeMonitorTicket(token); !errors.Is(err, ErrTicketInvalid) {
		t.Fatalf("票据应一次性: %v", err)
	}
}

func TestMonitorTicketExpires(t *testing.T) {
	resetOnline(t)
	onlineSessions.Add(NewLiveSession("s2", &SessionOpenInput{HostUuid: "0192d3e4-0000-7000-8000-000000000001"}))

	monitorTicketMu.Lock()
	monitorTickets["expired-token"] = monitorTicket{SessionID: "s2", Expires: time.Now().Add(-time.Second)}
	monitorTicketMu.Unlock()

	if _, err := ConsumeMonitorTicket("expired-token"); !errors.Is(err, ErrTicketExpired) {
		t.Fatalf("过期票据应返回 ErrTicketExpired: %v", err)
	}
}

func TestBastionMonitorTicketView(t *testing.T) {
	resetOnline(t)
	onlineSessions.Add(NewLiveSession("s3", &SessionOpenInput{HostUuid: "0192d3e4-0000-7000-8000-000000000001"}))

	view, err := BastionMonitorTicket("s3")
	if err != nil {
		t.Fatalf("签发票据失败: %v", err)
	}
	if view == nil || strings.Compare(view.Ticket, ``) == 0 || view.ExpiresAt == 0 {
		t.Fatalf("票据视图字段不完整: %+v", view)
	}
	if _, err := BastionMonitorTicket("missing"); !errors.Is(err, ErrSessionOffline) {
		t.Fatalf("离线会话应返回 ErrSessionOffline: %v", err)
	}
}

func TestIssueMonitorTicketPurgesExpired(t *testing.T) {
	resetOnline(t)
	onlineSessions.Add(NewLiveSession("s4", &SessionOpenInput{HostUuid: "0192d3e4-0000-7000-8000-000000000001"}))

	monitorTicketMu.Lock()
	monitorTickets["stale"] = monitorTicket{SessionID: "s4", Expires: time.Now().Add(-time.Minute)}
	monitorTicketMu.Unlock()

	if _, _, err := IssueMonitorTicket("s4"); err != nil {
		t.Fatalf("签发票据失败: %v", err)
	}
	monitorTicketMu.Lock()
	_, stillThere := monitorTickets["stale"]
	monitorTicketMu.Unlock()
	if stillThere {
		t.Fatal("签发时应顺带清理过期票据")
	}
}
