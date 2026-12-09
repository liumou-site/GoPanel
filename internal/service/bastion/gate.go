// gate.go 安全码门禁会话（内存态）。
//
// 通过校验的会话在此登记，并按 gateTTL 过期；进程重启即失效，
// 既节省存储，也让「重启后需重新校验」成为默认安全行为。
package bastion

import (
	"strings"
	"sync"
	"time"
)

// gateTTL 单个会话的安全码有效期（超过后需重新校验）
const gateTTL = 30 * time.Minute

var (
	gateMu     sync.RWMutex
	gatePassed = map[string]int64{}
)

// MarkGatePassed 标记某会话已通过安全码校验
func MarkGatePassed(token string) {
	if strings.Compare(token, ``) == 0 {
		return
	}
	gateMu.Lock()
	gatePassed[token] = time.Now().Unix()
	gateMu.Unlock()
}

// GateVerified 判断某会话是否在有效期内通过校验
func GateVerified(token string) bool {
	if strings.Compare(token, ``) == 0 {
		return false
	}
	gateMu.RLock()
	ts, ok := gatePassed[token]
	gateMu.RUnlock()
	if !ok {
		return false
	}
	if time.Now().Unix()-ts > int64(gateTTL.Seconds()) {
		gateMu.Lock()
		delete(gatePassed, token)
		gateMu.Unlock()
		return false
	}
	return true
}

// clearAllGatePassed 清空全部会话标记（安全码变更时调用）
func clearAllGatePassed() {
	gateMu.Lock()
	gatePassed = map[string]int64{}
	gateMu.Unlock()
}

// GateRequired 给定会话是否需要重新校验安全码
func GateRequired(token string) bool {
	if !SecurityEnabled() {
		return false
	}
	return !GateVerified(token)
}

// RequireGate 门禁断言：未通过校验时返回 ErrSecurityCodeRequired
func RequireGate(token string) error {
	if GateRequired(token) {
		return ErrSecurityCodeRequired
	}
	return nil
}
