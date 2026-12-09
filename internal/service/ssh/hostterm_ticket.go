// hostterm_ticket.go 宿主机终端一次性票据：签发、查询（是否安全码放行）与核销。
//
// 从 hostterm.go 拆出的原因：票据是「准入判定的一次性凭证」，与 PTY/WS 泵接是
// 两件独立的事——前者决定「谁能进来」，后者决定「进来之后怎么转发」。
//
// 票据与容器终端同构（60 秒 / 32 字节随机 / 单次核销），额外记录一个 ByCode：
// 由安全码放行签发的票据，WS 端点不再要求来源 IP 命中白名单（准入判定已在
// 签发时完成），否则「白名单外的本人在用设备」这条通道会被二次校验堵死。
package ssh

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"
)

// 票据参数（与容器终端同口径）。
const (
	// hostTermTicketTTL 票据有效期（签发到建立 WS 的窗口期）
	hostTermTicketTTL = 60 * time.Second
	// hostTermTicketBytes 随机票据字节数（hex 编码后 64 字符）
	hostTermTicketBytes = 32
)

// hostTermTicket 票据内容。
type hostTermTicket struct {
	Expires time.Time // 过期时刻
	// ByCode 该票据是由「安全码校验通过」签发的（来源 IP 不在白名单内）
	ByCode bool
}

var (
	hostTermTicketMu sync.Mutex
	hostTermTickets  = map[string]hostTermTicket{}
)

// IssueHostTerminalTicket 签发一次性宿主机终端票据，返回票据与过期时间（Unix 秒）。
//
// byCode 表示本次准入是「安全码校验通过」（来源 IP 不在白名单内）：WS 端点
// 只凭票据放行，因此这条信息必须随票据一起保存，否则连接会被 IP 校验再挡一次。
func IssueHostTerminalTicket(byCode bool) (string, int64, error) {
	if !HostTerminalAvailable() {
		return ``, 0, ErrHostTerminalUnavailable
	}
	buf := make([]byte, hostTermTicketBytes)
	if _, err := rand.Read(buf); err != nil {
		return ``, 0, err
	}
	token := hex.EncodeToString(buf)
	expires := time.Now().Add(hostTermTicketTTL)
	hostTermTicketMu.Lock()
	hostTermTickets[token] = hostTermTicket{Expires: expires, ByCode: byCode}
	// 顺带清理过期票据，避免长期运行下的内存增长
	now := time.Now()
	for key, ticket := range hostTermTickets {
		if now.After(ticket.Expires) {
			delete(hostTermTickets, key)
		}
	}
	hostTermTicketMu.Unlock()
	return token, expires.Unix(), nil
}

// HostTerminalTicketByCode 判断票据是否为「安全码放行」签发（只读不核销：
// 实际核销仍在 ServeHostTerminal 内完成，这里只用于升级前的准入判定）。
func HostTerminalTicketByCode(token string) bool {
	token = strings.TrimSpace(token)
	if strings.Compare(token, ``) == 0 {
		return false
	}
	hostTermTicketMu.Lock()
	defer hostTermTicketMu.Unlock()
	ticket, ok := hostTermTickets[token]
	if !ok || !ticket.ByCode {
		return false
	}
	return time.Now().Before(ticket.Expires)
}

// consumeHostTerminalTicket 核销票据（单次有效）。
func consumeHostTerminalTicket(token string) error {
	token = strings.TrimSpace(token)
	if strings.Compare(token, ``) == 0 {
		return errors.New(`连接票据无效或已被使用`)
	}
	hostTermTicketMu.Lock()
	ticket, ok := hostTermTickets[token]
	if ok {
		delete(hostTermTickets, token)
	}
	hostTermTicketMu.Unlock()
	if !ok {
		return errors.New(`连接票据无效或已被使用`)
	}
	if time.Now().After(ticket.Expires) {
		return errors.New(`连接票据已过期，请重新发起连接`)
	}
	return nil
}
