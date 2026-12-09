// ticket_test.go 一次性票据的签发前提、单次核销与过期语义。
package desktop

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// TestConsumeTicketSingleUse 票据只能核销一次。
func TestConsumeTicketSingleUse(t *testing.T) {
	token := `single-use-token`
	storeTicket(token, time.Now().Add(time.Minute))
	if err := consumeTicket(token); err != nil {
		t.Fatalf(`首次核销失败: %v`, err)
	}
	if err := consumeTicket(token); !errors.Is(err, ErrTicketInvalid) {
		t.Fatalf(`二次核销 = %v, want ErrTicketInvalid`, err)
	}
}

// TestConsumeTicketExpired 过期票据核销应返回 ErrTicketExpired。
func TestConsumeTicketExpired(t *testing.T) {
	token := `expired-token`
	storeTicket(token, time.Now().Add(-time.Second))
	if err := consumeTicket(token); !errors.Is(err, ErrTicketExpired) {
		t.Fatalf(`过期核销 = %v, want ErrTicketExpired`, err)
	}
}

// TestConsumeTicketEmpty 空票据直接拒绝（不允许拿空串碰运气）。
func TestConsumeTicketEmpty(t *testing.T) {
	for _, token := range []string{``, `   `} {
		if err := consumeTicket(token); !errors.Is(err, ErrTicketInvalid) {
			t.Fatalf(`空票据 %q 核销 = %v, want ErrTicketInvalid`, token, err)
		}
	}
}

// TestConsumeTicketCarriesUser 核销结果必须带回签发用户，供会话审计使用。
func TestConsumeTicketCarriesUser(t *testing.T) {
	token := `audit-token`
	ticketMu.Lock()
	tickets[token] = ticket{Expires: time.Now().Add(time.Minute), UserID: `admin`}
	ticketMu.Unlock()
	info, err := consumeTicketInfo(token)
	if err != nil {
		t.Fatalf(`核销失败: %v`, err)
	}
	if strings.Compare(info.UserID, `admin`) != 0 {
		t.Fatalf(`用户 ID = %q, want admin`, info.UserID)
	}
}

// TestIssueTicketDisabled 功能关闭时拒绝签发票据（前端因此拿到可读原因）。
func TestIssueTicketDisabled(t *testing.T) {
	restore := stubOptions()
	defer restore()
	Configure(Options{Enabled: false})
	if _, _, err := IssueTicket(`admin`); !errors.Is(err, ErrDisabled) {
		t.Fatalf(`IssueTicket = %v, want ErrDisabled`, err)
	}
}

// storeTicket 直接注入票据（绕过 preflight，专注核销逻辑）。
func storeTicket(token string, expires time.Time) {
	ticketMu.Lock()
	tickets[token] = ticket{Expires: expires}
	ticketMu.Unlock()
}
