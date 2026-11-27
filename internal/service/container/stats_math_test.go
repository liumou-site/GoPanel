// stats_math_test.go 容器资源使用率计算纯函数的单测。
package container

import (
	"testing"

	"github.com/moby/moby/api/types/container"
)

// TestCPUPercent CPU 使用率：cpuDelta / systemDelta * 核心数 * 100。
func TestCPUPercent(t *testing.T) {
	// 用例携带原始计数（函数参数上限 4 个，构造放结构体里）
	cases := []struct {
		name                  string
		cpuUsage, systemUsage uint64
		cores                 uint32
		preCPUUsage           uint64
		preSystemUsage        uint64
		want                  float64
	}{
		{`双核 50%`, 300, 1000, 2, 100, 600, 100}, // 200/400*2*100
		{`单核回退`, 300, 1000, 0, 100, 600, 50},    // 无核心数按 1 核
		{`CPU 增量非正`, 100, 1000, 2, 100, 600, 0}, // cpuDelta<=0
		{`系统增量非正`, 300, 600, 2, 100, 600, 0},    // systemDelta<=0
		{`零界`, 0, 0, 1, 0, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := &container.StatsResponse{}
			s.CPUStats.CPUUsage.TotalUsage = tc.cpuUsage
			s.CPUStats.SystemUsage = tc.systemUsage
			s.CPUStats.OnlineCPUs = tc.cores
			s.PreCPUStats.CPUUsage.TotalUsage = tc.preCPUUsage
			s.PreCPUStats.SystemUsage = tc.preSystemUsage
			if got := cpuPercent(s); got != tc.want {
				t.Errorf("cpuPercent = %v，期望 %v", got, tc.want)
			}
		})
	}
}

// TestMemPercent 内存使用率；未设限额（limit<=0）返回 0。
func TestMemPercent(t *testing.T) {
	s := &container.StatsResponse{}
	s.MemoryStats.Usage, s.MemoryStats.Limit = 50, 200
	if got := memPercent(s); got != 25 {
		t.Errorf("memPercent = %v，期望 25", got)
	}
	s.MemoryStats.Limit = 0
	if got := memPercent(s); got != 0 {
		t.Errorf("未设限额应返回 0，实际 %v", got)
	}
}

// TestMemCacheBytes 缓存字节：cgroup v1 取 cache，v2 回退 inactive_file。
func TestMemCacheBytes(t *testing.T) {
	mk := func(stats map[string]uint64) *container.StatsResponse {
		s := &container.StatsResponse{}
		s.MemoryStats.Stats = stats
		return s
	}
	if got := memCacheBytes(mk(map[string]uint64{`cache`: 7})); got != 7 {
		t.Errorf("cgroup v1 cache = %v，期望 7", got)
	}
	if got := memCacheBytes(mk(map[string]uint64{`inactive_file`: 9})); got != 9 {
		t.Errorf("cgroup v2 回退 inactive_file = %v，期望 9", got)
	}
	// 两个键都有时优先 cache
	if got := memCacheBytes(mk(map[string]uint64{`cache`: 7, `inactive_file`: 9})); got != 7 {
		t.Errorf("应优先 cache，实际 %v", got)
	}
	if got := memCacheBytes(mk(nil)); got != 0 {
		t.Errorf("无统计应返回 0，实际 %v", got)
	}
}

// TestRound2 保留两位小数（四舍五入）。
func TestRound2(t *testing.T) {
	cases := map[float64]float64{
		0:       0,
		2.5:     2.5,
		3.14159: 3.14,
		1.00501: 1.01,
		123.456: 123.46,
	}
	for in, want := range cases {
		if got := round2(in); got != want {
			t.Errorf("round2(%v) = %v，期望 %v", in, got, want)
		}
	}
}
