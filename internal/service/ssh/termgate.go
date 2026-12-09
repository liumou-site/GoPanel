// termgate.go 宿主机终端安全码的会话门禁与失败限速（内存态）。
//
// 门禁：安全码通过后按会话登记，terminalGateTTL 内免重复输入；进程重启即失效
// （重启后重新校验是默认安全行为，也不需要落库）。
//
// 登记项绑定「安全码版本」（安全码记录的摘要）：安全码一旦被改动——不论
// 来自网页还是命令行 `-rsc`（另一个进程直接改库）——旧会话标记立刻失效。
// 只按时间判断会留下一个空洞：重置后旧会话仍能用旧知识继续绕过白名单 30 分钟；
// 用摘要而不是 UpdatedAt（秒级）当版本，还避开了「同一秒内改两次」的碰撞。
//
// 限速：安全码最短 4 位，而终端等价 root Shell —— 不做限速时，一个已登录的
// 会话可以对着接口高频试码。这里按「会话 + 来源 IP」统计失败次数：
// terminalAttemptLimit 次失败后锁定 terminalLockDuration，锁定期间一律拒绝
// （如实告知，不做任何静默放行）。成功一次即清零。
package ssh

import (
	"strings"
	"sync"
	"time"
)

// 门禁与限速参数。
const (
	// terminalGateTTL 单次安全码校验通过后的免重复输入时长
	terminalGateTTL = 30 * time.Minute
	// terminalAttemptWindow 失败计数窗口（窗口过后重新计数）
	terminalAttemptWindow = 10 * time.Minute
	// terminalAttemptLimit 窗口内允许的连续失败次数
	terminalAttemptLimit = 5
	// terminalLockDuration 超过失败次数后的锁定时长
	terminalLockDuration = 10 * time.Minute
)

// terminalGateState 门禁与限速状态。
var terminalGateState struct {
	mu      sync.Mutex
	passed  map[string]terminalGateEntry // 会话标识 → 通过记录
	attempt map[string]*terminalAttempt  // 会话+IP → 失败计数
}

// terminalGateEntry 一条「已通过安全码」的会话记录。
type terminalGateEntry struct {
	at      int64  // 通过时刻（Unix 秒）
	version string // 通过时的安全码版本（安全码摘要，任何改动都会改变它）
}

// terminalAttempt 单来源的失败计数。
type terminalAttempt struct {
	count     int   // 窗口内失败次数
	windowAt  int64 // 窗口起点（Unix 秒）
	lockUntil int64 // 锁定截止时刻（Unix 秒，0 表示未锁定）
}

// MarkTerminalGatePassed 标记某会话已通过安全码校验（记录当前安全码版本）。
func MarkTerminalGatePassed(session string) {
	if strings.Compare(session, ``) == 0 {
		return
	}
	record, err := loadTerminalSecurity()
	if err != nil || strings.Compare(record.Hash, ``) == 0 {
		return // 没有安全码就没有「已通过」这回事
	}
	terminalGateState.mu.Lock()
	defer terminalGateState.mu.Unlock()
	if terminalGateState.passed == nil {
		terminalGateState.passed = map[string]terminalGateEntry{}
	}
	terminalGateState.passed[session] = terminalGateEntry{at: time.Now().Unix(), version: record.Hash}
}

// TerminalSecurityPassed 该会话是否可凭安全码访问终端：
// 已设置安全码 + 会话在有效期内通过过校验 + 安全码在通过之后未被改动。
func TerminalSecurityPassed(session string) bool {
	if strings.Compare(session, ``) == 0 {
		return false
	}
	record, err := loadTerminalSecurity()
	if err != nil || strings.Compare(record.Hash, ``) == 0 {
		return false
	}
	now := time.Now().Unix()
	terminalGateState.mu.Lock()
	defer terminalGateState.mu.Unlock()
	entry, ok := terminalGateState.passed[session]
	if !ok {
		return false
	}
	expired := now-entry.at > int64(terminalGateTTL.Seconds())
	if expired || strings.Compare(entry.version, record.Hash) != 0 {
		delete(terminalGateState.passed, session)
		return false
	}
	return true
}

// ClearTerminalGate 清空全部会话标记（同一进程内安全码变更 / 重置时调用）。
func ClearTerminalGate() {
	terminalGateState.mu.Lock()
	terminalGateState.passed = map[string]terminalGateEntry{}
	terminalGateState.attempt = map[string]*terminalAttempt{}
	terminalGateState.mu.Unlock()
}

// TerminalAttemptBlocked 该来源是否处于锁定状态。
func TerminalAttemptBlocked(key string) bool {
	if strings.Compare(key, ``) == 0 {
		return false
	}
	now := time.Now().Unix()
	terminalGateState.mu.Lock()
	defer terminalGateState.mu.Unlock()
	attempt, ok := terminalGateState.attempt[key]
	if !ok || attempt.lockUntil == 0 {
		return false
	}
	if now >= attempt.lockUntil {
		// 锁定已过期：清掉该来源的计数，给回正常重试机会
		delete(terminalGateState.attempt, key)
		return false
	}
	return true
}

// TerminalAttemptRemain 锁定剩余秒数（提示语用；未锁定返回 0）。
func TerminalAttemptRemain(key string) int64 {
	terminalGateState.mu.Lock()
	defer terminalGateState.mu.Unlock()
	attempt, ok := terminalGateState.attempt[key]
	if !ok {
		return 0
	}
	if remain := attempt.lockUntil - time.Now().Unix(); remain > 0 {
		return remain
	}
	return 0
}

// NoteTerminalAttempt 记录一次校验结果：成功清零，失败累计并在达到上限时锁定。
func NoteTerminalAttempt(key string, success bool) {
	if strings.Compare(key, ``) == 0 {
		return
	}
	now := time.Now().Unix()
	terminalGateState.mu.Lock()
	defer terminalGateState.mu.Unlock()
	if success {
		delete(terminalGateState.attempt, key)
		return
	}
	if terminalGateState.attempt == nil {
		terminalGateState.attempt = map[string]*terminalAttempt{}
	}
	attempt, ok := terminalGateState.attempt[key]
	if !ok || now-attempt.windowAt > int64(terminalAttemptWindow.Seconds()) {
		attempt = &terminalAttempt{windowAt: now}
		terminalGateState.attempt[key] = attempt
	}
	attempt.count++
	if attempt.count >= terminalAttemptLimit {
		attempt.lockUntil = now + int64(terminalLockDuration.Seconds())
	}
}
