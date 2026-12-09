// stats_engine_test.go 容器资源统计 / 磁盘占用经伪引擎的单测。
package container

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
)

// TestContainerStatsViaEngine 批量采样：CPU / 内存使用率与计数映射。
func TestContainerStatsViaEngine(t *testing.T) {
	mk := func() container.StatsResponse {
		var s container.StatsResponse
		s.CPUStats.CPUUsage.TotalUsage = 300
		s.CPUStats.SystemUsage = 1000
		s.CPUStats.OnlineCPUs = 2
		s.PreCPUStats.CPUUsage.TotalUsage = 100
		s.PreCPUStats.SystemUsage = 600
		s.MemoryStats.Usage = 50
		s.MemoryStats.Limit = 200
		s.MemoryStats.Stats = map[string]uint64{`cache`: 7}
		s.Read = time.Now()
		s.Networks = map[string]container.NetworkStats{
			`eth0`: {RxBytes: 1234, TxBytes: 567},
		}
		return s
	}
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/containers/c11111111111/stats`, http.StatusOK, mk())
	// 未挂载路由的容器采样失败按 0 处理，不中断整体
	s := &Service{}

	rows, err := s.ContainerStats([]string{`c11111111111`, `c-no-such`})
	// 错误与数据双 nil 都要查
	if err != nil {
		t.Fatalf("ContainerStats 不应报错: %v", err)
	}
	if rows == nil {
		t.Fatal("成功时不应返回 nil 数据")
	}
	if len(rows) != 2 {
		t.Fatalf("应返回 2 条统计，实际 %d", len(rows))
	}
	got := rows[0]
	if strings.Compare(got.ID, `c11111111111`) != 0 {
		t.Errorf("ID = %q", got.ID)
	}
	if got.CPU != 100 || got.Mem != 25 {
		t.Errorf("使用率 = cpu %v mem %v，期望 100/25", got.CPU, got.Mem)
	}
	if got.CPUTotalUsage != 300 || got.SystemCPU != 1000 || got.Cores != 2 {
		t.Errorf("CPU 计数映射异常: %+v", got)
	}
	if got.MemUsage != 50 || got.MemCache != 7 || got.MemLimit != 200 {
		t.Errorf("内存计数映射异常: %+v", got)
	}
	if got.NetRxBytes != 1234 || got.NetTxBytes != 567 {
		t.Errorf("网络累计计数映射异常: %+v", got)
	}
	if got.NetRxRate != 0 || got.NetTxRate != 0 {
		t.Errorf("首次采样速率应为 0: %+v", got)
	}
	// 采样失败的容器按 0 处理且保留 ID
	failed := rows[1]
	if strings.Compare(failed.ID, `c-no-such`) != 0 {
		t.Errorf("失败项应保留 ID，实际 %+v", failed)
	}
}

// TestContainerSizeViaEngine 容器磁盘占用（inspect with size）。
func TestContainerSizeViaEngine(t *testing.T) {
	rw, rootfs := int64(1234), int64(5678)
	inspect := sampleInspect(t)
	inspect.ID = `c11111111111`
	inspect.SizeRw = &rw
	inspect.SizeRootFs = &rootfs
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/containers/c11111111111/json`, http.StatusOK, inspect)
	s := &Service{}

	size, err := s.ContainerSize(`c11111111111`)
	// 错误与数据双 nil 都要查
	if err != nil {
		t.Fatalf("ContainerSize 不应报错: %v", err)
	}
	if size == nil {
		t.Fatal("成功时不应返回 nil 数据")
	}
	if strings.Compare(size.ID, `c11111111111`) != 0 || size.SizeRW != 1234 || size.SizeRootFs != 5678 {
		t.Errorf("磁盘占用映射异常: %+v", size)
	}

	// 引擎报错透传
	f.handleJSON(`GET`, `/containers/gone/json`, http.StatusNotFound,
		map[string]string{`message`: `No such container: gone`})
	res, err := s.ContainerSize(`gone`)
	if err == nil {
		t.Fatal("引擎报错时应返回错误")
	}
	if res != nil {
		t.Errorf("出错时不应返回数据，实际 %+v", res)
	}
}
