// monitor_ticket.go 会话旁观票据：一次性、短时效的内存票据。
//
// 与终端连接票据同理——WebSocket 无法携带 Authorization 头，
// 因此先由带鉴权的 HTTP 接口签发票据，再用票据建立旁观通道。
package bastion

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"sync"
	"time"
)

const (
	// monitorTicketTTL 旁观票据有效期
	monitorTicketTTL = 60 * time.Second
	// monitorTicketBytes 随机票据字节数
	monitorTicketBytes = 32
)

// monitorTicket 旁观票据内容
type monitorTicket struct {
	SessionID string    // 目标会话号
	Expires   time.Time // 过期时刻
}

var (
	monitorTicketMu sync.Mutex
	monitorTickets  = map[string]monitorTicket{}
)

// IssueMonitorTicket 为在线会话签发一次性旁观票据（会话不在线时返回 ErrSessionOffline）。
func IssueMonitorTicket(sessionID string) (string, int64, error) {
	if err := RequireFeatureEnabled(); err != nil {
		return ``, 0, err
	}
	id := strings.TrimSpace(sessionID)
	if strings.Compare(id, ``) == 0 {
		return ``, 0, ErrInvalidInput
	}
	if _, ok := onlineSessions.Get(id); !ok {
		return ``, 0, ErrSessionOffline
	}
	buf := make([]byte, monitorTicketBytes)
	if _, err := rand.Read(buf); err != nil {
		return ``, 0, err
	}
	token := hex.EncodeToString(buf)
	expires := time.Now().Add(monitorTicketTTL)
	monitorTicketMu.Lock()
	monitorTickets[token] = monitorTicket{SessionID: id, Expires: expires}
	now := time.Now()
	for k, t := range monitorTickets {
		if now.After(t.Expires) {
			delete(monitorTickets, k)
		}
	}
	monitorTicketMu.Unlock()
	return token, expires.Unix(), nil
}

// ConsumeMonitorTicket 核销旁观票据（单次有效），返回目标会话号。
func ConsumeMonitorTicket(token string) (string, error) {
	if err := RequireFeatureEnabled(); err != nil {
		return ``, err
	}
	token = strings.TrimSpace(token)
	if strings.Compare(token, ``) == 0 {
		return ``, ErrTicketInvalid
	}
	monitorTicketMu.Lock()
	t, ok := monitorTickets[token]
	if ok {
		delete(monitorTickets, token)
	}
	monitorTicketMu.Unlock()
	if !ok {
		return ``, ErrTicketInvalid
	}
	if time.Now().After(t.Expires) {
		return ``, ErrTicketExpired
	}
	return t.SessionID, nil
}

// BastionMonitorTicket 面向 handler 的旁观票据签发入口。
func BastionMonitorTicket(sessionID string) (*MonitorTicketView, error) {
	token, expires, err := IssueMonitorTicket(sessionID)
	if err != nil {
		return nil, err
	}
	return &MonitorTicketView{Ticket: token, ExpiresAt: expires}, nil
}

// MonitorTicketView 旁观票据响应
type MonitorTicketView struct {
	Ticket    string `json:"ticket"`     // 一次性旁观票据（用于建立 WebSocket 旁观通道）
	ExpiresAt int64  `json:"expires_at"` // 过期时间戳（秒）
}
