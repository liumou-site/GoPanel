// token.go 登录令牌（Bearer）管理：登录发放、鉴权解析、登出吊销。
//
// 新前端（client.ts）以 `Authorization: Bearer <token>` 携带登录态；
// 后端沿用 scs cookie 会话的同时，以本存储补齐令牌通道，
// 两者在 AuthRequired 中间件中任一命中即视为已登录。
//
// 清理策略：后台 ticker 定期清理过期令牌（默认 10 分钟一轮）；
// 不在 Issue 时全量遍历（O(n) 会随令牌量线性抬高登录开销），
// Resolve 命中过期令牌时惰性删除单条。
package auth

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"sync"
	"time"
)

// DefaultTokenTTL 令牌默认有效期（与 scs 会话 24h 对齐）。
const DefaultTokenTTL = 24 * time.Hour

// tokenCleanupInterval 过期令牌后台清理间隔。
const tokenCleanupInterval = 10 * time.Minute

type tokenEntry struct {
	// userID 令牌所属用户 ID
	userID string
	// authVersion 签发时用户的认证版本；用户改密/禁用后版本递增，旧令牌失效
	authVersion uint
	// expiresAt 过期时间点（超过即视为失效）
	expiresAt time.Time
}

// TokenManager 进程内令牌存储（重启后失效，与 scs 内存会话行为一致）。
type TokenManager struct {
	// mu 保护 tokens 的读写锁
	mu sync.RWMutex
	// ttl 令牌有效期（默认 24h）
	ttl time.Duration
	// tokens 令牌字符串 → 令牌条目
	tokens map[string]tokenEntry
	// stop 后台清理 goroutine 退出信号
	stop chan struct{}
	// stopOnce 保证 stop 只关闭一次
	stopOnce sync.Once
}

// NewTokenManager 创建令牌管理器并启动后台过期清理。
func NewTokenManager(ttl time.Duration) *TokenManager {
	if ttl <= 0 {
		ttl = DefaultTokenTTL
	}
	m := &TokenManager{
		ttl:    ttl,
		tokens: make(map[string]tokenEntry),
		stop:   make(chan struct{}),
	}
	go m.cleanupLoop()
	return m
}

// cleanupLoop 定期清理过期令牌（进程生命周期内运行）。
func (m *TokenManager) cleanupLoop() {
	ticker := time.NewTicker(tokenCleanupInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			m.purgeExpired()
		case <-m.stop:
			return
		}
	}
}

// Close 停止后台清理（测试与优雅退出使用）。
func (m *TokenManager) Close() {
	m.stopOnce.Do(func() { close(m.stop) })
}

// purgeExpired 清理全部已过期令牌。
func (m *TokenManager) purgeExpired() {
	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, e := range m.tokens {
		if now.After(e.expiresAt) {
			delete(m.tokens, k)
		}
	}
}

// Issue 为指定用户发放新令牌（无版本校验场景的便捷方法）。
func (m *TokenManager) Issue(userID string) string {
	return m.IssueWithVersion(userID, 0)
}

// IssueWithVersion 为指定用户发放绑定认证版本的令牌。
func (m *TokenManager) IssueWithVersion(userID string, authVersion uint) string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return ``
	}
	token := hex.EncodeToString(b)
	m.mu.Lock()
	m.tokens[token] = tokenEntry{userID: userID, authVersion: authVersion, expiresAt: time.Now().Add(m.ttl)}
	m.mu.Unlock()
	return token
}

// Resolve 解析令牌，返回用户 ID；令牌不存在或已过期返回空串。
func (m *TokenManager) Resolve(token string) string {
	uid, _ := m.ResolveWithVersion(token)
	return uid
}

// ResolveWithVersion 解析令牌，返回用户 ID 与签发时的认证版本。
func (m *TokenManager) ResolveWithVersion(token string) (string, uint) {
	if strings.Compare(token, ``) == 0 {
		return ``, 0
	}
	m.mu.RLock()
	e, ok := m.tokens[token]
	m.mu.RUnlock()
	if !ok {
		return ``, 0
	}
	if time.Now().After(e.expiresAt) {
		m.Revoke(token)
		return ``, 0
	}
	return e.userID, e.authVersion
}

// Revoke 吊销令牌（登出 / 过期清理）。
func (m *TokenManager) Revoke(token string) {
	if strings.Compare(token, ``) == 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.tokens, token)
}
