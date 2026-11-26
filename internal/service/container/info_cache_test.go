package container

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/goleak"
)

// testInfoService 用采集替身构造服务，避免单测依赖真实 Docker 引擎。
func testInfoService(collect func(*SystemInfo) (*SystemInfo, error)) *Service {
	return &Service{info: infoCache{collect: collect}}
}

// 连续读概览只触发一次采集：GET 路径只读内存缓存。
func TestInfoCacheReadsMemoryOnly(t *testing.T) {
	var calls atomic.Int32
	svc := testInfoService(func(*SystemInfo) (*SystemInfo, error) {
		calls.Add(1)
		return &SystemInfo{Version: `24.0.7`, ContainersTotal: 3}, nil
	})
	for i := 0; i < 6; i++ {
		info, err := svc.Info()
		if err != nil {
			t.Fatalf("读取概览失败：%v", err)
		}
		if info.Version != `24.0.7` || info.ContainersTotal != 3 {
			t.Fatalf("概览数据不符：%+v", info)
		}
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("期望只采集 1 次，实际 %d 次", got)
	}
}

// 静态快照采集一次后，后续刷新复用已缓存的引擎版本，不再重复采。
func TestRefreshInfoReusesStaticSnapshot(t *testing.T) {
	var firstNil, secondCached bool
	count := 0
	svc := testInfoService(func(static *SystemInfo) (*SystemInfo, error) {
		count++
		if count == 1 {
			firstNil = static == nil
		} else {
			secondCached = static != nil && static.Version == `24.0.7`
		}
		return &SystemInfo{Version: `24.0.7`}, nil
	})
	if _, err := svc.Info(); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RefreshInfo(); err != nil {
		t.Fatal(err)
	}
	if !firstNil || !secondCached {
		t.Fatalf("静态快照复用失败：首次 nil=%v，后续命中=%v", firstNil, secondCached)
	}
}

// 写操作失效后异步触发一次重采，计数随之更新。
func TestInvalidateInfoTriggersRefresh(t *testing.T) {
	var calls atomic.Int32
	svc := testInfoService(func(*SystemInfo) (*SystemInfo, error) {
		calls.Add(1)
		return &SystemInfo{Version: `24.0.7`, ContainersTotal: int(calls.Load())}, nil
	})
	first, err := svc.Info()
	if err != nil {
		t.Fatal(err)
	}
	svc.InvalidateInfo()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		svc.info.mu.Lock()
		collecting, at := svc.info.collecting, svc.info.dynamicAt
		svc.info.mu.Unlock()
		if !collecting && !at.IsZero() && calls.Load() > 1 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if calls.Load() <= 1 {
		t.Fatalf("失效后未触发重采：calls=%d", calls.Load())
	}
	if after, err := svc.Info(); err != nil || after.ContainersTotal <= first.ContainersTotal {
		t.Fatalf("失效后缓存未更新：%+v, err=%v", after, err)
	}
	time.Sleep(20 * time.Millisecond) // 等待异步刷新 goroutine 收尾，避免 goleak 误报
}

// 采集失败保留上一份缓存，概览不会因为一次引擎抖动变成全 0。
func TestCollectFailureKeepsPreviousCache(t *testing.T) {
	fail := false
	svc := testInfoService(func(*SystemInfo) (*SystemInfo, error) {
		if fail {
			return nil, errors.New(`engine down`)
		}
		return &SystemInfo{Version: `24.0.7`, ContainersTotal: 5}, nil
	})
	if _, err := svc.Info(); err != nil {
		t.Fatal(err)
	}
	fail = true
	info, err := svc.RefreshInfo()
	if err != nil {
		t.Fatalf("失败时应返回旧缓存：%v", err)
	}
	if info.ContainersTotal != 5 {
		t.Fatalf("旧缓存被覆盖：%+v", info)
	}
}

// 调用方拿到的是副本，改写不会污染内存缓存。
func TestInfoReturnsCacheCopy(t *testing.T) {
	svc := testInfoService(func(*SystemInfo) (*SystemInfo, error) {
		return &SystemInfo{Version: `24.0.7`}, nil
	})
	first, err := svc.Info()
	if err != nil {
		t.Fatal(err)
	}
	first.Version = `changed`
	second, err := svc.Info()
	if err != nil {
		t.Fatal(err)
	}
	if second.Version != `24.0.7` {
		t.Fatalf("缓存被外部改写：%s", second.Version)
	}
}

// 后台刷新与失效触发的 goroutine 在测试收尾时已全部退出。
func TestInfoCacheNoGoroutineLeak(t *testing.T) {
	defer goleak.VerifyNone(t)
	var calls atomic.Int32
	svc := testInfoService(func(*SystemInfo) (*SystemInfo, error) {
		calls.Add(1)
		return &SystemInfo{Version: `24.0.7`}, nil
	})
	if _, err := svc.Info(); err != nil {
		t.Fatal(err)
	}
	svc.InvalidateInfo()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) && calls.Load() < 2 {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(30 * time.Millisecond)
}
