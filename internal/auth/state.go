package auth

import (
	"sync"
	"time"
)

// UserStateVerifier 返回用户当前认证版本与禁用状态。
// 由 server 装配时注入，供认证中间件每次请求复核会话/令牌是否已被吊销。
type UserStateVerifier func(username string) (authVersion uint, disabled bool, err error)

const userStateCacheTTL = 5 * time.Second

type cachedUserState struct {
	version  uint
	disabled bool
	at       time.Time
}

var (
	stateVerifierMu sync.RWMutex
	stateVerifier   UserStateVerifier

	userStateMu    sync.RWMutex
	userStateCache = map[string]cachedUserState{}
)

// SetUserStateVerifier 注入用户状态查询实现（启动装配时调用一次），同时清空旧缓存。
func SetUserStateVerifier(fn UserStateVerifier) {
	stateVerifierMu.Lock()
	stateVerifier = fn
	stateVerifierMu.Unlock()
	ResetUserStateCache()
}

// ResetUserStateCache 清空认证状态缓存（测试/重载隔离）。
func ResetUserStateCache() {
	userStateMu.Lock()
	userStateCache = map[string]cachedUserState{}
	userStateMu.Unlock()
}

// InvalidateUserState 立即失效指定用户的认证状态缓存。
func InvalidateUserState(username string) {
	userStateMu.Lock()
	delete(userStateCache, username)
	userStateMu.Unlock()
}

// VerifyUserState 校验用户仍处于启用状态且认证版本未过期。
// expectedVersion 为 0 表示调用方（API Key / 进程内调用）未绑定版本，仅校验账号状态。
func VerifyUserState(username string, expectedVersion uint) bool {
	stateVerifierMu.RLock()
	fn := stateVerifier
	stateVerifierMu.RUnlock()
	if fn == nil {
		return true
	}
	now := time.Now()
	userStateMu.RLock()
	cached, ok := userStateCache[username]
	userStateMu.RUnlock()
	if !ok || now.Sub(cached.at) > userStateCacheTTL {
		version, disabled, err := fn(username)
		if err != nil {
			return false
		}
		cached = cachedUserState{version: version, disabled: disabled, at: now}
		userStateMu.Lock()
		userStateCache[username] = cached
		userStateMu.Unlock()
	}
	version, disabled := cached.version, cached.disabled
	if disabled {
		return false
	}
	if expectedVersion != 0 && version != expectedVersion {
		return false
	}
	return true
}
