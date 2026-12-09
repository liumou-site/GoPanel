package database

import (
	"strings"
	"testing"
	"time"
)

// newFakeLive 构造不持有 PTY 的会话（仅测注册表/生命周期）。
func newFakeLive(id string, started time.Time) *terminalLive {
	return &terminalLive{
		ID: id, StartedAt: started, lastSeen: started, attached: true,
		closeCh: make(chan struct{}), ring: newTerminalRing(64),
	}
}

func TestTerminalSessionRegistryCRUD(t *testing.T) {
	r := newTerminalSessionRegistry()
	s := newFakeLive(`s1`, time.Now())
	r.Add(s)
	if r.Count() != 1 {
		t.Fatalf("Add 后应 1 个会话，实际 %d", r.Count())
	}
	got, ok := r.Get(`s1`)
	if !ok || strings.Compare(got.ID, `s1`) != 0 {
		t.Fatalf("Get 失败: %v %v", got, ok)
	}
	if len(r.List()) != 1 || r.Remove(`s1`) == nil || r.Count() != 0 {
		t.Fatal("List/Remove 不符预期")
	}
	r.Add(nil) // 空值忽略
	if r.Count() != 0 {
		t.Fatal("nil 会话不应被注册")
	}
}

func TestTerminalSessionListSorted(t *testing.T) {
	r := newTerminalSessionRegistry()
	now := time.Now()
	r.Add(newFakeLive(`b`, now.Add(2*time.Second)))
	r.Add(newFakeLive(`a`, now))
	list := r.List()
	if len(list) != 2 || strings.Compare(list[0].ID, `a`) != 0 || strings.Compare(list[1].ID, `b`) != 0 {
		t.Fatalf("List 应按建立时间升序，实际 %v", list)
	}
}

func TestTerminalLiveAttachDetach(t *testing.T) {
	s := newFakeLive(`s1`, time.Now())
	s.ring.Write([]byte("history"))
	replay, out := s.Attach()
	if strings.Compare(string(replay), "history") != 0 {
		t.Fatalf("重连应回放历史输出，实际 %q", replay)
	}
	if !s.IsAttached() || out == nil {
		t.Fatal("Attach 后应处于连接态且有输出通道")
	}
	// 二次 Attach 会顶掉旧订阅（旧通道关闭）
	_, out2 := s.Attach()
	if _, ok := <-out; ok {
		t.Fatal("旧订阅通道应被关闭")
	}
	if err := s.Write([]byte("x")); err != ErrTerminalSessionNotFound {
		t.Fatalf("无底层流时 Write 应返回哨兵错误，实际 %v", err)
	}
	_ = out2
	s.Detach()
	if s.IsAttached() || s.DetachedAt().IsZero() {
		t.Fatal("Detach 后应记录脱离时刻")
	}
}

func TestTerminalLiveCloseIdempotent(t *testing.T) {
	s := newFakeLive(`s1`, time.Now())
	s.Close(`force_closed`)
	s.Close(`again`)
	if strings.Compare(s.CloseReason(), `force_closed`) != 0 {
		t.Fatalf("Close 应幂等且保留首次原因，实际 %q", s.CloseReason())
	}
	select {
	case <-s.Closed():
	default:
		t.Fatal("Close 后关闭信号应可读")
	}
	if s.IsAttached() {
		t.Fatal("Close 后不应仍为连接态")
	}
}

func TestTerminalRegistryReapExpiresDetached(t *testing.T) {
	r := newTerminalSessionRegistry()
	s := newFakeLive(`s1`, time.Now().Add(-time.Hour))
	s.registry = r
	r.Add(s)
	s.Detach()
	if n := r.Reap(time.Now().Add(time.Hour)); n != 1 {
		t.Fatalf("过期脱离会话应被回收，实际 %d", n)
	}
	if r.Count() != 0 || strings.Compare(s.CloseReason(), `expired`) != 0 {
		t.Fatal("回收后应注销且标记为 expired")
	}
	// 活跃会话不受影响
	live := newFakeLive(`s2`, time.Now())
	r.Add(live)
	if n := r.Reap(time.Now().Add(time.Hour)); n != 0 || r.Count() != 1 {
		t.Fatal("活跃会话不应被回收")
	}
}

func TestTerminalRegistryViewsAndClose(t *testing.T) {
	s := newFakeLive(`s1`, time.Now())
	terminalSessions.Add(s)
	defer terminalSessions.Remove(s.ID)
	views := TerminalSessionViews()
	found := false
	for _, v := range views {
		if strings.Compare(v.SessionID, `s1`) == 0 {
			found = true
		}
	}
	if !found {
		t.Fatal("会话视图应包含已注册会话")
	}
	if err := CloseTerminalSession(`s1`); err != nil {
		t.Fatalf("强制关闭失败: %v", err)
	}
	if err := CloseTerminalSession(`missing`); err != ErrTerminalSessionNotFound {
		t.Fatalf("不存在的会话应返回哨兵错误，实际 %v", err)
	}
}
