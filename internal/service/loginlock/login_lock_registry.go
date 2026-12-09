// login_lock_registry.go 登录失败锁定的内存注册表：状态查询、解锁与批量清理。
//
// 与 login_lock.go 的分工：前者描述「一次失败如何影响计数与锁定」这一
// 策略语义，这里只负责记录集的增删查与过期淘汰。数据仅存进程内存，
// 重启即失效（不落库、不写文件），终端解锁（-ul）与单元测试都直接复用本文件。
package loginlock

import (
	"sort"
	"strings"
	"time"
)

// Reset 登录成功后清除指定 IP 的失败状态
func (s *LoginLockService) Reset(ip string) {
	key := normalizeIP(ip)
	if strings.Compare(key, ``) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.entries, key)
}

// Unlock 解除指定 IP 的锁定并清零失败计数。
// 返回 false 表示该 IP 当前既不在锁定期也没有失败记录。
func (s *LoginLockService) Unlock(ip string) bool {
	key := normalizeIP(ip)
	if strings.Compare(key, ``) == 0 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.entries[key]; !ok {
		return false
	}
	delete(s.entries, key)
	return true
}

// Clear 清空全部记录（用于终端批量解锁）
func (s *LoginLockService) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = make(map[string]*LoginLockState)
}

// LockedList 当前处于锁定期的黑名单 IP（按解锁时间升序）
func (s *LoginLockService) LockedList() []LoginLockState {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowFunc()
	locked := make([]LoginLockState, 0, len(s.entries))
	for key, entry := range s.entries {
		// 只清「既未锁定、计数也已归零」的条目；未达阈值的失败计数必须保留，
		// 否则管理员查看一次黑名单就会把正在累积的爆破计数重置。
		if s.evictExpiredLocked(entry) {
			delete(s.entries, key)
			continue
		}
		if entry.LockedAt(now) {
			locked = append(locked, *entry)
		}
	}
	sort.Slice(locked, func(i, j int) bool { return locked[i].LockedUntil.Before(locked[j].LockedUntil) })
	return locked
}

// UnlockAll 批量解锁（解锁全部或指定的若干 IP），返回实际解锁的 IP 列表
func (s *LoginLockService) UnlockAll(ips ...string) []string {
	if len(ips) == 0 {
		cleared := s.lockedIPs()
		s.Clear()
		return cleared
	}
	unlocked := make([]string, 0, len(ips))
	for _, ip := range ips {
		if s.Unlock(ip) {
			unlocked = append(unlocked, normalizeIP(ip))
		}
	}
	return unlocked
}

// lockedIPs 当前锁定中的 IP 列表
func (s *LoginLockService) lockedIPs() []string {
	states := s.LockedList()
	ips := make([]string, 0, len(states))
	for _, state := range states {
		ips = append(ips, state.IP)
	}
	return ips
}

// evictExpiredLocked 清除已过期的锁定标记与超窗失败计数（调用方需持有锁）。
// 返回 true 表示条目已无任何有效状态，可安全从 map 删除。
func (s *LoginLockService) evictExpiredLocked(entry *LoginLockState) bool {
	now := s.nowFunc()
	if !entry.LockedUntil.IsZero() && !now.Before(entry.LockedUntil) {
		entry.LockedUntil = time.Time{}
		entry.Failures = 0
	}
	if entry.Failures > 0 && entry.LockedUntil.IsZero() && now.Sub(entry.LastFailure) > s.config.FailWindow {
		entry.Failures = 0
	}
	return entry.Failures <= 0 && entry.LockedUntil.IsZero()
}

// evictOverflowLocked 条目数超过硬上限时淘汰过期记录，仍超限则随机淘汰
// 未锁定条目（保留当前 key，避免刚写入的失败计数被自己清掉）。
func (s *LoginLockService) evictOverflowLocked(now time.Time, keep string) {
	if len(s.entries) <= loginLockMaxEntries {
		return
	}
	for key, entry := range s.entries {
		if strings.Compare(key, keep) != 0 && s.evictExpiredLocked(entry) {
			delete(s.entries, key)
		}
	}
	if len(s.entries) <= loginLockMaxEntries {
		return
	}
	for key, entry := range s.entries {
		if strings.Compare(key, keep) == 0 || entry.LockedAt(now) {
			continue
		}
		delete(s.entries, key)
		if len(s.entries) <= loginLockMaxEntries/2 {
			return
		}
	}
}
