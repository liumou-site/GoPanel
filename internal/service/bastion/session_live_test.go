package bastion

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"
)

func TestLiveSessionDefaults(t *testing.T) {
	live := NewLiveSession("sid-1", &SessionOpenInput{HostUuid: "0192d3e4-0000-7000-8000-000000000009", HostName: "web", Username: "admin"})
	if strings.Compare(live.SessionID, "sid-1") != 0 || strings.Compare(live.HostUuid, "0192d3e4-0000-7000-8000-000000000009") != 0 || strings.Compare(live.HostName, "web") != 0 {
		t.Fatalf("会话字段未填充: %+v", live)
	}
	if strings.Compare(live.Protocol, bastiondata.ProtocolSSH) != 0 {
		t.Fatalf("协议应默认为 ssh: %q", live.Protocol)
	}
	if cols, rows := live.Size(); cols != 80 || rows != 24 {
		t.Fatalf("默认终端尺寸应为 80x24: %dx%d", cols, rows)
	}
	if live.MonitorCount() != 0 {
		t.Fatalf("初始旁观人数应为 0: %d", live.MonitorCount())
	}
	// 空入参不应 panic
	if strings.Compare(NewLiveSession("sid-2", nil).HostUuid, "") != 0 {
		t.Fatal("空入参应得到零值会话")
	}
}

func TestLiveSessionSizeAndIdle(t *testing.T) {
	live := NewLiveSession("sid", &SessionOpenInput{HostUuid: "0192d3e4-0000-7000-8000-000000000001"})
	live.InitSize(120, 40)
	if cols, rows := live.Size(); cols != 120 || rows != 40 {
		t.Fatalf("初始尺寸未记录: %dx%d", cols, rows)
	}
	live.Resize(100, 30)
	if cols, rows := live.Size(); cols != 100 || rows != 30 {
		t.Fatalf("窗口变化未记录: %dx%d", cols, rows)
	}
	live.Resize(0, 0) // 非法尺寸应忽略
	if cols, _ := live.Size(); cols != 100 {
		t.Fatalf("非法尺寸不应覆盖: %d", cols)
	}
	live.Touch()
	if live.IdleFor() > time.Second {
		t.Fatalf("Touch 后空闲时长应很小: %v", live.IdleFor())
	}
	if live.Duration() < 0 {
		t.Fatalf("会话时长不应为负: %v", live.Duration())
	}
}

func TestLiveSessionMonitorFanout(t *testing.T) {
	live := NewLiveSession("sid", &SessionOpenInput{HostUuid: "0192d3e4-0000-7000-8000-000000000001"})
	var mu sync.Mutex
	var got []string
	remove := live.AddMonitor("k1", func(b []byte) error {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, string(b))
		return nil
	})
	if live.MonitorCount() != 1 {
		t.Fatalf("旁观人数应为 1: %d", live.MonitorCount())
	}
	// 发送失败的旁观者应被自动摘除
	remove2 := live.AddMonitor("k2", func([]byte) error { return errors.New("closed") })

	live.WriteOutput([]byte("hello"))
	mu.Lock()
	if len(got) != 1 || strings.Compare(got[0], "hello") != 0 {
		t.Fatalf("旁观者应收到输出: %+v", got)
	}
	mu.Unlock()
	if live.MonitorCount() != 1 {
		t.Fatalf("写失败的旁观者应被摘除: %d", live.MonitorCount())
	}
	// 空输出不应分发
	live.WriteOutput(nil)
	mu.Lock()
	if len(got) != 1 {
		t.Fatalf("空输出不应分发: %+v", got)
	}
	mu.Unlock()

	remove()
	remove2()
	if live.MonitorCount() != 0 {
		t.Fatalf("注销后旁观人数应为 0: %d", live.MonitorCount())
	}
	// 非法旁观参数不应注册，且返回的注销函数可安全调用
	noop := live.AddMonitor(``, nil)
	noop()
	if live.MonitorCount() != 0 {
		t.Fatalf("非法参数不应注册旁观者: %d", live.MonitorCount())
	}
}

func TestLiveSessionCloseIsIdempotent(t *testing.T) {
	live := NewLiveSession("sid", &SessionOpenInput{HostUuid: "0192d3e4-0000-7000-8000-000000000001"})
	if strings.Compare(live.CloseReason(), ``) != 0 {
		t.Fatalf("未关闭时结束方式应为空: %q", live.CloseReason())
	}
	live.Close(bastiondata.CloseByAdmin)
	live.Close(bastiondata.CloseBySelf) // 二次调用应被忽略
	if strings.Compare(live.CloseReason(), bastiondata.CloseByAdmin) != 0 {
		t.Fatalf("结束方式应保持首次值: %q", live.CloseReason())
	}
	select {
	case <-live.Closed():
	default:
		t.Fatal("关闭后通道应立即可读")
	}
	// 空原因回落到 self
	other := NewLiveSession("sid2", &SessionOpenInput{HostUuid: "0192d3e4-0000-7000-8000-000000000001"})
	other.Close(``)
	if strings.Compare(other.CloseReason(), bastiondata.CloseBySelf) != 0 {
		t.Fatalf("空原因应回落 self: %q", other.CloseReason())
	}
}

func TestSessionRegistry(t *testing.T) {
	reg := NewSessionRegistry()
	a := NewLiveSession("a", &SessionOpenInput{HostUuid: "0192d3e4-0000-7000-8000-000000000001"})
	b := NewLiveSession("b", &SessionOpenInput{HostUuid: "0192d3e4-0000-7000-8000-000000000002"})
	b.StartedAt = a.StartedAt.Add(time.Second)
	reg.Add(a)
	reg.Add(b)
	if reg.Count() != 2 {
		t.Fatalf("注册表应有 2 条: %d", reg.Count())
	}
	list := reg.List()
	if len(list) != 2 || strings.Compare(list[0].SessionID, `a`) != 0 {
		t.Fatalf("列表应按开始时间升序: %+v", list)
	}
	if _, ok := reg.Get("a"); !ok {
		t.Fatal("应按会话号取到会话")
	}
	if _, ok := reg.Get("missing"); ok {
		t.Fatal("不存在的会话不应命中")
	}
	if removed := reg.Remove("a"); removed == nil || strings.Compare(removed.SessionID, "a") != 0 {
		t.Fatalf("注销应返回被移除会话: %+v", removed)
	}
	if reg.Remove("a") != nil {
		t.Fatal("重复注销应返回 nil")
	}
	reg.Add(nil)            // 应被忽略
	reg.Add(&LiveSession{}) // 空会话号应被忽略
	if reg.Count() != 1 {
		t.Fatalf("非法注册应被忽略: %d", reg.Count())
	}
	reg.Reset()
	if reg.Count() != 0 {
		t.Fatalf("Reset 后应为空: %d", reg.Count())
	}
}
