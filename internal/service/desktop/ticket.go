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
	"fmt"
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
	UserID  string    // 签发票据的登录用户（用于会话审计；WS 路由本身不带鉴权头）
}

var (
	ticketMu sync.Mutex
	tickets  = map[string]ticket{}
)

// IssueTicket 签发一次性远程桌面票据，返回票据与过期时间（Unix 秒）。
// 环境不满足（未启用 / 非 Linux root / 无桌面 / 缺依赖）时直接拒绝签发，
// 让前端在管理页就拿到可读原因，而不是等到 WS 建立后才失败。
// userID 会随票据带入 WS 会话审计。
func IssueTicket(userID string) (string, int64, error) {
	opt := currentOptions()
	if err := preflight(opt); err != nil {
		return ``, 0, err
	}
	// 画面链路：真实握手能通才签发票据，把 fail 的原因（guacd 原文 + 该改哪项配置）
	// 直接返回给管理页，而不是让用户在新标签页里才看到「连接失败」。
	// 采集端尚未监听时跳过 —— WS 阶段 ensureVNC 拉起之后才可能验证；
	// 结论走 10 秒缓存，页面刚自检过时这里不会二次建连。
	if vncReachable(opt.vncProbeAddr()) {
		if outcome := probeLink(opt); !outcome.ok {
			return ``, 0, fmt.Errorf(`画面链路不通（%s → %s）：%s。%s`,
				opt.GuacdAddr, opt.guacdVNCAddr(), outcome.reason, linkHint(opt))
		}
	}
	buf := make([]byte, ticketBytes)
	if _, err := rand.Read(buf); err != nil {
		return ``, 0, err
	}
	token := hex.EncodeToString(buf)
	expires := time.Now().Add(ticketTTL)
	ticketMu.Lock()
	tickets[token] = ticket{Expires: expires, UserID: strings.TrimSpace(userID)}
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

// consumeTicket 核销票据（单次有效），保留错误返回给只关心成败的调用方。
//
//nolint:unused // 保留给测试与调用方只关心成败的场景。
func consumeTicket(token string) error {
	_, err := consumeTicketInfo(token)
	return err
}

// consumeTicketInfo 核销票据并返回票内信息（用户 ID 用于审计）。
func consumeTicketInfo(token string) (ticket, error) {
	token = strings.TrimSpace(token)
	if strings.Compare(token, ``) == 0 {
		return ticket{}, ErrTicketInvalid
	}
	ticketMu.Lock()
	t, ok := tickets[token]
	if ok {
		delete(tickets, token)
	}
	ticketMu.Unlock()
	if !ok {
		return ticket{}, ErrTicketInvalid
	}
	if time.Now().After(t.Expires) {
		return ticket{}, ErrTicketExpired
	}
	return t, nil
}
