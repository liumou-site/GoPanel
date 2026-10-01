package loginlock

import (
	"testing"
	"time"
)

// 登录失败锁定：连续失败达阈值即锁定；成功重置；窗口过期重新计数；
// 解禁后重新计数；锁定期内拦截。
// 注意：State().Locked() 使用真实时钟，测试统一用 State().LockedAt(虚拟时间)。

func newTestService(now time.Time) *LoginLockService {
	s := newLoginLockService(LoginLockConfig{
		Enabled:     true,
		MaxFailures: 3,
		LockTTL:     5 * time.Minute,
		FailWindow:  10 * time.Minute,
	})
	s.nowFunc = func() time.Time { return now }
	return s
}

func lockedAt(s *LoginLockService, ip string, at time.Time) bool {
	return s.State(ip).LockedAt(at)
}

func TestFailureCountsAndLocks(t *testing.T) {
	now := time.Date(2026, 9, 16, 10, 0, 0, 0, time.Local)
	s := newTestService(now)
	if lockedAt(s, "10.0.0.1", now) {
		t.Fatal("初始不应锁定")
	}
	s.Failure("10.0.0.1")
	if lockedAt(s, "10.0.0.1", now) {
		t.Fatal("失败 1 次不应锁定")
	}
	s.Failure("10.0.0.1")
	if lockedAt(s, "10.0.0.1", now) {
		t.Fatal("失败 2 次不应锁定")
	}
	st := s.Failure("10.0.0.1")
	if !lockedAt(s, "10.0.0.1", now) {
		t.Fatal("失败 3 次应锁定")
	}
	if st.Failures != 3 {
		t.Fatalf("状态异常: %+v", st)
	}
	if st.LockedAt(now) && st.RemainingAt(now) <= 0 || st.RemainingAt(now) > 5*time.Minute {
		t.Fatalf("剩余锁定时间应在 (0, 5m]: %v", st.RemainingAt(now))
	}
}

func TestLockExpiryThenRecount(t *testing.T) {
	now := time.Date(2026, 9, 16, 10, 0, 0, 0, time.Local)
	s := newTestService(now)
	for i := 0; i < 3; i++ {
		s.Failure("10.0.0.2")
	}
	if !lockedAt(s, "10.0.0.2", now) {
		t.Fatal("应已锁定")
	}
	// 锁定过期后再次失败：重置计数并重新锁定
	now = now.Add(10 * time.Minute)
	s.nowFunc = func() time.Time { return now }
	st := s.Failure("10.0.0.2")
	if st.Failures != 1 {
		t.Fatalf("锁定过期后应重置计数，实际 %d", st.Failures)
	}
	if lockedAt(s, "10.0.0.2", now) {
		t.Fatal("重置计数后不应立即锁定")
	}
}

func TestFailWindowResetsCount(t *testing.T) {
	now := time.Date(2026, 9, 16, 10, 0, 0, 0, time.Local)
	s := newTestService(now)
	s.Failure("10.0.0.3")
	now = now.Add(11 * time.Minute) // 超过失败计数窗口
	s.nowFunc = func() time.Time { return now }
	st := s.Failure("10.0.0.3")
	if st.Failures != 1 {
		t.Fatalf("窗口过期后应重置计数，实际 %d", st.Failures)
	}
}

func TestResetOnLoginSuccess(t *testing.T) {
	now := time.Date(2026, 9, 16, 10, 0, 0, 0, time.Local)
	s := newTestService(now)
	for i := 0; i < 2; i++ {
		s.Failure("10.0.0.4")
	}
	s.Reset("10.0.0.4")
	st := s.State("10.0.0.4")
	if st.Failures != 0 {
		t.Fatalf("登录成功后应清零，实际 %+v", st)
	}
	if s.Unlock("10.0.0.4") {
		t.Fatal("已重置的 IP 不应可解锁")
	}
}

func TestUnlockAndClear(t *testing.T) {
	now := time.Date(2026, 9, 16, 10, 0, 0, 0, time.Local)
	s := newTestService(now)
	for i := 0; i < 3; i++ {
		s.Failure("10.0.0.5")
	}
	if !s.Unlock("10.0.0.5") {
		t.Fatal("锁定 IP 应可解锁")
	}
	if lockedAt(s, "10.0.0.5", now) {
		t.Fatal("解锁后不应再锁定")
	}
	for i := 0; i < 3; i++ {
		s.Failure("10.0.0.6")
	}
	if len(s.LockedList()) != 1 {
		t.Fatalf("黑名单应有 1 个 IP，实际 %d", len(s.LockedList()))
	}
	s.Clear()
	if len(s.LockedList()) != 0 {
		t.Fatal("Clear 后黑名单应为空")
	}
}

func TestDisabledServiceDoesNotLock(t *testing.T) {
	now := time.Date(2026, 9, 16, 10, 0, 0, 0, time.Local)
	s := newLoginLockService(LoginLockConfig{Enabled: false, MaxFailures: 3, LockTTL: time.Minute, FailWindow: time.Minute})
	s.nowFunc = func() time.Time { return now }
	for i := 0; i < 5; i++ {
		st := s.Failure("10.0.0.7")
		if st.LockedAt(now) {
			t.Fatal("禁用时不应锁定")
		}
	}
	if s.IsLocked("10.0.0.7") {
		t.Fatal("禁用时 IsLocked 应为 false")
	}
}

func TestNormalizeIP(t *testing.T) {
	cases := map[string]string{
		"10.0.0.8":       "10.0.0.8",
		" 10.0.0.9 ":     "10.0.0.9",
		"10.0.0.10:8080": "10.0.0.10",
		"::1":            "::1",
		"":               "",
		"not-an-ip":      "",
	}
	for in, want := range cases {
		if got := normalizeIP(in); got != want {
			t.Errorf("normalizeIP(%q) = %q, 期望 %q", in, got, want)
		}
	}
}
