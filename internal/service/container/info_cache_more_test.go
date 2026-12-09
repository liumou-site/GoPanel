// info_cache_more_test.go 概览缓存边界：静态快照失效重采与并发等待的单测。
package container

import (
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/goleak"
)

// TestInvalidateStaticInfo 静态快照清空后重新完整采集（不再复用旧版本号）。
func TestInvalidateStaticInfo(t *testing.T) {
	// 最后执行：断言本测试触发的异步失效刷新不残留 goroutine
	defer goleak.VerifyNone(t)
	var mu sync.Mutex
	statics := []*SystemInfo{}
	s := &Service{}
	s.info.collect = func(static *SystemInfo) (*SystemInfo, error) {
		mu.Lock()
		defer mu.Unlock()
		statics = append(statics, static)
		return &SystemInfo{Version: `v1`, ContainersTotal: len(statics)}, nil
	}

	// 第一次采集：static 为空，缓存静态快照
	if _, err := s.RefreshInfo(); err != nil {
		t.Fatalf("首次采集失败: %v", err)
	}
	s.statusCache = &DaemonStatus{}

	// 清空静态快照（含异步失效），下一轮必须以 static=nil 完整重采
	s.InvalidateStaticInfo()
	if s.statusCache != nil {
		t.Error("InvalidateStaticInfo 应同时清空守护进程状态缓存")
	}
	if _, err := s.RefreshInfo(); err != nil {
		t.Fatalf("失效后采集失败: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(statics) < 2 {
		t.Fatalf("应至少采集两次，实际 %d", len(statics))
	}
	// 失效后的两次采集（异步失效 + 显式刷新）都拿不到旧静态快照
	if statics[1] != nil {
		t.Errorf("失效后应以 static=nil 重采，实际 %+v", statics[1])
	}
}

// TestWarmStartCollectsAtBoot 启动预热：进程起来就把概览写进缓存，
// 首次读取不再触发采集，也不必挂在一轮完整采集上等待。
func TestWarmStartCollectsAtBoot(t *testing.T) {
	var calls atomic.Int32
	s := &Service{}
	s.info.collect = func(*SystemInfo) (*SystemInfo, error) {
		calls.Add(1)
		return &SystemInfo{Version: `24.0.7`, ContainersTotal: 4}, nil
	}
	s.WarmStart()

	info, err := s.Info()
	if err != nil {
		t.Fatalf("预热后读取失败: %v", err)
	}
	if strings.Compare(info.Version, `24.0.7`) != 0 || info.ContainersTotal != 4 {
		t.Fatalf("预热快照内容不符: %+v", info)
	}
	if calls.Load() != 1 {
		t.Fatalf("预热后读取不应再触发采集，实际采集 %d 次", calls.Load())
	}
	if info.CollectedAt == 0 {
		t.Errorf("预热快照应带采集时间，前端据此显示「更新于」")
	}
}

// TestWaitForInfoConcurrent 冷启动并发读取共享一次采集，后到者经 waitForInfo 拿到同一快照。
func TestWaitForInfoConcurrent(t *testing.T) {
	// 最后执行：wg.Join 之后再断言无 goroutine 泄露
	defer goleak.VerifyNone(t)
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	calls := 0
	var mu sync.Mutex
	s := &Service{}
	s.info.collect = func(*SystemInfo) (*SystemInfo, error) {
		once.Do(func() { close(started) })
		<-release
		mu.Lock()
		calls++
		mu.Unlock()
		return &SystemInfo{Version: `v1`, ContainersTotal: 3}, nil
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _ = s.Info() // 首个调用进入采集并阻塞
	}()
	<-started

	// 第二个调用到达时采集进行中 → 走 waitForInfo 等待同一份结果
	wg.Add(1)
	results := make(chan *SystemInfo, 1)
	go func() {
		defer wg.Done()
		info, err := s.Info()
		if err != nil {
			t.Errorf("等待采集不应报错: %v", err)
			results <- nil
			return
		}
		results <- info
	}()

	// 放行采集；两个调用都应拿到同一快照
	time.Sleep(50 * time.Millisecond) // 确保第二个调用已进入等待
	close(release)
	wg.Wait()
	got := <-results
	// 错误与数据双 nil 都要查
	if got == nil {
		t.Fatal("等待者应拿到快照")
	}
	if strings.Compare(got.Version, `v1`) != 0 || got.ContainersTotal != 3 {
		t.Errorf("快照内容 = %+v", got)
	}
	mu.Lock()
	defer mu.Unlock()
	if calls != 1 {
		t.Errorf("并发冷启动应只采集一次，实际 %d", calls)
	}
}
