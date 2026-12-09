// terminal_registry.go 数据库终端会话的进程内注册表（节点本地）。
//
// 仿 internal/service/bastion/session_registry.go 的模式。票据、PTY 与注册表
// 都在目标节点进程内，主节点只透传 Upgrade，因此不做跨节点聚合。
package database

import (
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

const (
	// terminalMaxSessions 单进程常驻会话上限
	terminalMaxSessions = 64
	// terminalGracePeriod WS 断开后 PTY 保留时长
	terminalGracePeriod = 30 * time.Minute
	// terminalReapPeriod 过期会话扫描周期
	terminalReapPeriod = 30 * time.Second
)

// ErrTerminalSessionNotFound 会话不存在或已失效。
var ErrTerminalSessionNotFound = errors.New(`终端会话不存在或已结束`)

// terminalSessionRegistry 在线会话注册表。
type terminalSessionRegistry struct {
	mu    sync.RWMutex
	items map[string]*terminalLive
}

func newTerminalSessionRegistry() *terminalSessionRegistry {
	return &terminalSessionRegistry{items: map[string]*terminalLive{}}
}

// Add 注册会话（空值忽略，同号覆盖）。
func (r *terminalSessionRegistry) Add(s *terminalLive) {
	if s == nil || strings.Compare(s.ID, ``) == 0 {
		return
	}
	r.mu.Lock()
	r.items[s.ID] = s
	r.mu.Unlock()
}

// Remove 注销并返回被移除的会话。
func (r *terminalSessionRegistry) Remove(id string) *terminalLive {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.items[id]
	if !ok {
		return nil
	}
	delete(r.items, id)
	return s
}

// Get 按会话号取在线会话。
func (r *terminalSessionRegistry) Get(id string) (*terminalLive, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.items[id]
	return s, ok
}

// List 返回全部会话（按建立时间升序，展示稳定）。
func (r *terminalSessionRegistry) List() []*terminalLive {
	r.mu.RLock()
	out := make([]*terminalLive, 0, len(r.items))
	for _, s := range r.items {
		out = append(out, s)
	}
	r.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].StartedAt.Before(out[j].StartedAt) })
	return out
}

// Count 当前会话数。
func (r *terminalSessionRegistry) Count() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.items)
}

// Reap 回收已脱离且超过宽限期的会话；超上限时先淘汰最老的脱离会话。
// 返回被关闭的会话数。关闭动作在锁外执行，避免与 Close 内部的 Remove 死锁。
func (r *terminalSessionRegistry) Reap(now time.Time) int {
	rows := r.List()
	expired := make([]*terminalLive, 0)
	detached := make([]*terminalLive, 0)
	for _, s := range rows {
		if s.IsAttached() {
			continue
		}
		detached = append(detached, s)
		if now.Sub(s.DetachedAt()) > terminalGracePeriod {
			expired = append(expired, s)
		}
	}
	overflow := len(rows) - terminalMaxSessions
	if overflow > 0 {
		for i := 0; i < overflow && i < len(detached); i++ {
			found := false
			for _, e := range expired {
				if strings.Compare(e.ID, detached[i].ID) == 0 {
					found = true
					break
				}
			}
			if !found {
				expired = append(expired, detached[i])
			}
		}
	}
	for _, s := range expired {
		s.Close(`expired`)
	}
	return len(expired)
}

// CloseReason 会话结束原因（供日志与测试）。
func (s *terminalLive) CloseReason() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.closeReason
}

// terminalSessions 全局单例。
var terminalSessions = newTerminalSessionRegistry()

func init() { go terminalSessions.reapLoop() }

// reapLoop 周期性回收过期会话。
func (r *terminalSessionRegistry) reapLoop() {
	ticker := time.NewTicker(terminalReapPeriod)
	defer ticker.Stop()
	for now := range ticker.C {
		r.Reap(now)
	}
}

// TerminalSessionViews 在线会话视图列表（供登录态 REST 调用）。
func TerminalSessionViews() []*database.DBTerminalSessionView {
	rows := terminalSessions.List()
	out := make([]*database.DBTerminalSessionView, 0, len(rows))
	for _, s := range rows {
		out = append(out, s.View())
	}
	return out
}

// CloseTerminalSession 强制关闭单个会话。
func CloseTerminalSession(id string) error {
	s, ok := terminalSessions.Get(id)
	if !ok {
		return ErrTerminalSessionNotFound
	}
	s.Close(`force_closed`)
	return nil
}

// CloseAllTerminalSessions 强制关闭全部会话，返回关闭数。
func CloseAllTerminalSessions() int {
	rows := terminalSessions.List()
	for _, s := range rows {
		s.Close(`force_closed_all`)
	}
	return len(rows)
}
