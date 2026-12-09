// session_registry.go 在线会话注册表（进程内）。
//
// 与 gate.go 一样是「重启即失效」的内存态：进程内维护 sessionID -> *LiveSession，
// 终端建立时注册、收尾时移除。数据库中的 bastion_session 是持久化留痕，
// 两者由 service 层保持一致。
package bastion

import (
	"sort"
	"strings"
	"sync"
)

// SessionRegistry 在线会话注册表。
type SessionRegistry struct {
	mu    sync.RWMutex            // 读写锁
	items map[string]*LiveSession // 会话号 -> 在线会话
}

// NewSessionRegistry 创建注册表。
func NewSessionRegistry() *SessionRegistry {
	return &SessionRegistry{items: map[string]*LiveSession{}}
}

// Add 注册会话（同号覆盖）。
func (r *SessionRegistry) Add(s *LiveSession) {
	if s == nil || strings.Compare(s.SessionID, ``) == 0 {
		return
	}
	r.mu.Lock()
	r.items[s.SessionID] = s
	r.mu.Unlock()
}

// Remove 注销并返回被移除的会话。
func (r *SessionRegistry) Remove(id string) *LiveSession {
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
func (r *SessionRegistry) Get(id string) (*LiveSession, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.items[id]
	return s, ok
}

// List 返回全部在线会话（按开始时间升序，保证展示稳定）。
func (r *SessionRegistry) List() []*LiveSession {
	r.mu.RLock()
	out := make([]*LiveSession, 0, len(r.items))
	for _, s := range r.items {
		out = append(out, s)
	}
	r.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].StartedAt.Before(out[j].StartedAt) })
	return out
}

// Count 在线会话数。
func (r *SessionRegistry) Count() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.items)
}

// Reset 清空注册表（仅供测试使用）。
func (r *SessionRegistry) Reset() {
	r.mu.Lock()
	r.items = map[string]*LiveSession{}
	r.mu.Unlock()
}

// onlineSessions 全局在线会话注册表。
var onlineSessions = NewSessionRegistry()

// OnlineSession 按会话号取在线会话（供旁观与强制下线使用）。
func OnlineSession(id string) (*LiveSession, bool) { return onlineSessions.Get(id) }

// OnlineSessionCount 当前在线会话数。
func OnlineSessionCount() int { return onlineSessions.Count() }

// OnlineSessionList 当前在线会话列表。
func OnlineSessionList() []*LiveSession { return onlineSessions.List() }
