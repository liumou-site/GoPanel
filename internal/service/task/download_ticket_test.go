package task

import (
	"strings"
	"testing"
	"time"
)

func TestDownloadTicketIssueAndResolve(t *testing.T) {
	token, expires, err := IssueDownloadTicket(`task-1`)
	if err != nil || strings.Compare(token, ``) == 0 {
		t.Fatalf(`IssueDownloadTicket: token=%q err=%v`, token, err)
	}
	if expires <= time.Now().Unix() {
		t.Fatalf(`票据过期时间应大于当前时间: %d`, expires)
	}
	if id, ok := ResolveDownloadTicket(token); !ok || strings.Compare(id, `task-1`) != 0 {
		t.Fatalf(`resolve=%q,%v want task-1,true`, id, ok)
	}
	// 允许重复解析以兼容浏览器 Range 分段下载
	if _, ok := ResolveDownloadTicket(token); !ok {
		t.Fatal(`未过期票据应可重复使用`)
	}
}

func TestDownloadTicketRejectsInvalidAndExpired(t *testing.T) {
	if _, ok := ResolveDownloadTicket(`not-a-ticket`); ok {
		t.Fatal(`未知票据必须拒绝`)
	}
	token, _, err := IssueDownloadTicket(`task-2`)
	if err != nil {
		t.Fatal(err)
	}
	downloadTicketMu.Lock()
	item := downloadTickets[token]
	item.expires = time.Now().Add(-time.Second)
	downloadTickets[token] = item
	downloadTicketMu.Unlock()
	if _, ok := ResolveDownloadTicket(token); ok {
		t.Fatal(`过期票据必须拒绝`)
	}
}
