// ticket.go 远程桌面连接票据。
//
// 与宿主机终端 / 容器终端 / 实时指标同构：浏览器 WebSocket 无法携带
// Authorization 头，先经登录态接口签发一次性短时效票据，WS 凭票据连接。
// 各域各自持有票据集合是仓库既有约定（bastion / docker / sysinfo / ssh
// 均如此），此处沿用，避免为单一场景引入全局共享状态。
package desktop

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"
)

// 票据错误哨兵（handler 据此区分 403 与其它错误）。
var (
	// ErrTicketInvalid 票据无效或已被使用
	ErrTicketInvalid = errors.New(`连接票据无效或已被使用`)
	// ErrTicketExpired 票据已过期
	ErrTicketExpired = errors.New(`连接票据已过期，请重新发起连接`)
)

const (
	// ticketTTL 票据有效期（签发到建立 WS 的窗口期）
	ticketTTL = 60 * time.Second
	// ticketBytes 随机票据字节数（hex 编码后 64 字符）
	ticketBytes = 32
)

// ticket 票据内容。
type ticket struct {
	Expires time.Time // 过期时刻
}

var (
	ticketMu sync.Mutex
	tickets  = map[string]ticket{}
)

// IssueTicket 签发一次性远程桌面票据，返回票据与过期时间（Unix 秒）。
// 环境不满足（未启用 / 非 Linux root / 无桌面 / 缺依赖）时直接拒绝签发，
// 让前端在管理页就拿到可读原因，而不是等到 WS 建立后才失败。
func IssueTicket() (string, int64, error) {
	opt := currentOptions()
	if err := preflight(opt); err != nil {
		return ``, 0, err
	}
	buf := make([]byte, ticketBytes)
	if _, err := rand.Read(buf); err != nil {
		return ``, 0, err
	}
	token := hex.EncodeToString(buf)
	expires := time.Now().Add(ticketTTL)
	ticketMu.Lock()
	tickets[token] = ticket{Expires: expires}
	// 顺带清理过期票据，避免长期运行下的内存增长
	now := time.Now()
	for k, t := range tickets {
		if now.After(t.Expires) {
			delete(tickets, k)
		}
	}
	ticketMu.Unlock()
	return token, expires.Unix(), nil
}

// consumeTicket 核销票据（单次有效）。
func consumeTicket(token string) error {
	token = strings.TrimSpace(token)
	if token == `` {
		return ErrTicketInvalid
	}
	ticketMu.Lock()
	t, ok := tickets[token]
	if ok {
		delete(tickets, token)
	}
	ticketMu.Unlock()
	if !ok {
		return ErrTicketInvalid
	}
	if time.Now().After(t.Expires) {
		return ErrTicketExpired
	}
	return nil
}
