package bastion

import (
	"strings"
	"testing"
	"time"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"
)

// shrinkIdle 缩短空闲检查周期与超时，便于在毫秒级验证看护逻辑。
func shrinkIdle(t *testing.T, timeout time.Duration) {
	t.Helper()
	oldInterval, oldTimeout := idleCheckInterval, IdleTimeout()
	idleCheckInterval = 5 * time.Millisecond
	SetIdleTimeout(timeout)
	t.Cleanup(func() {
		idleCheckInterval = oldInterval
		SetIdleTimeout(oldTimeout)
	})
}

func TestGuardIdleClosesIdleSession(t *testing.T) {
	shrinkIdle(t, 20*time.Millisecond)
	live := NewLiveSession("idle-1", &SessionOpenInput{HostUuid: "0192d3e4-0000-7000-8000-000000000001"})
	stop := make(chan struct{})
	defer close(stop)
	go guardIdle(live, stop)

	select {
	case <-live.Closed():
	case <-time.After(3 * time.Second):
		t.Fatal("空闲超时未触发断开")
	}
	if strings.Compare(live.CloseReason(), bastiondata.CloseByIdle) != 0 {
		t.Fatalf("结束方式应为 idle: %q", live.CloseReason())
	}
}

func TestGuardIdleDisabledWhenTimeoutZero(t *testing.T) {
	shrinkIdle(t, 0)
	live := NewLiveSession("idle-2", &SessionOpenInput{HostUuid: "0192d3e4-0000-7000-8000-000000000001"})
	stop := make(chan struct{})
	defer close(stop)
	go guardIdle(live, stop)

	time.Sleep(50 * time.Millisecond)
	select {
	case <-live.Closed():
		t.Fatal("关闭空闲超时后不应断开会话")
	default:
	}
}

func TestGuardIdleStopsOnSignal(t *testing.T) {
	shrinkIdle(t, time.Hour)
	live := NewLiveSession("idle-3", &SessionOpenInput{HostUuid: "0192d3e4-0000-7000-8000-000000000001"})
	stop := make(chan struct{})
	go guardIdle(live, stop)
	close(stop)

	time.Sleep(30 * time.Millisecond)
	select {
	case <-live.Closed():
		t.Fatal("看护停止后不应断开会话")
	default:
	}
}

func TestGuardIdleExitsWhenSessionClosed(t *testing.T) {
	shrinkIdle(t, time.Hour)
	live := NewLiveSession("idle-4", &SessionOpenInput{HostUuid: "0192d3e4-0000-7000-8000-000000000001"})
	done := make(chan struct{})
	go func() {
		guardIdle(live, make(chan struct{}))
		close(done)
	}()
	live.Close(bastiondata.CloseByAdmin)

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("会话关闭后看护应退出")
	}
}

func TestGuardIdleNilSession(t *testing.T) {
	guardIdle(nil, make(chan struct{})) // 不应 panic
}

func TestSetIdleTimeoutNormalizesNegative(t *testing.T) {
	old := IdleTimeout()
	t.Cleanup(func() { SetIdleTimeout(old) })
	SetIdleTimeout(-time.Second)
	if IdleTimeout() != 0 {
		t.Fatalf("负数应归一为 0（关闭空闲超时）: %v", IdleTimeout())
	}
	SetIdleTimeout(time.Minute)
	if IdleTimeout() != time.Minute {
		t.Fatalf("设置未生效: %v", IdleTimeout())
	}
}

func TestStartSessionRecorderBindsRecorder(t *testing.T) {
	live := NewLiveSession("rec-1", &SessionOpenInput{HostUuid: "0192d3e4-0000-7000-8000-000000000001", Account: "root"})
	startSessionRecorder(live, 24, 80)
	rec := live.Recorder()
	if rec == nil {
		t.Fatal("应为会话创建录制器")
	}
	if strings.Compare(rec.Path(), ``) == 0 {
		t.Fatal("录制路径不应为空")
	}
	live.WriteOutput([]byte("data"))
	if rec.Size() <= 0 {
		t.Fatalf("输出应写入录制文件: %d", rec.Size())
	}
	_ = rec.Close()
	startSessionRecorder(nil, 24, 80) // 不应 panic
}
