// stats.go 容器资源使用率统计（CPU / 内存）。
//
// 利用 Docker 引擎的 IncludePreviousSample 一次取两份采样，
// 由守护进程按 1 秒间隔采集前一采样，前端无需轮询即可拿到 CPU 增量；
// 同时携带原始计数（累计 CPU 时间、内存用量 / 缓存 / 限额），
// 供列表悬浮弹窗展示完整资源信息（对齐 1Panel 的资源详情浮层）。
package container

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// ContainerStat 单容器资源使用率（百分比 + 悬浮详情原始计数）。
type ContainerStat struct {
	ID  string  `json:"id"`  // 容器 ID
	CPU float64 `json:"cpu"` // CPU 使用率（%）
	Mem float64 `json:"mem"` // 内存使用率（%）

	// 详情字段：原始计数（悬浮弹窗展示，字段语义见各注释）
	CPUTotalUsage int64 `json:"cpu_total_usage"` // 容器累计 CPU 时间（纳秒）
	SystemCPU     int64 `json:"system_cpu"`      // 系统累计 CPU 时间（纳秒）
	Cores         int   `json:"cores"`           // 在线核心数
	MemUsage      int64 `json:"mem_usage"`       // 内存使用（字节）
	MemCache      int64 `json:"mem_cache"`       // 缓存使用（字节；cgroup v1 取 cache，v2 回退 inactive_file）
	MemLimit      int64 `json:"mem_limit"`       // 内存限额（字节；未设限时为主机总内存）
}

// containerStatsWorkers 并发采样上限：守护进程每个容器要采两针（间隔 1s），
// 无上限并行会让 PV 被 N 个容器同时压住，Docker API 也可能被瞬时打满。
const containerStatsWorkers = 8

// ContainerStats 批量查询容器资源使用率（CPU/内存百分比 + 详情计数）。
//
// 使用 IncludePreviousSample 让守护进程采集两份采样，计算 CPU 增量；
// 容器已停止或引擎暂未返回数据时按 0 处理，不中断整体结果。
// 采用固定 worker 池（最多 containerStatsWorkers 个）而非每容器一个 goroutine。
func (s *Service) ContainerStats(ids []string) ([]ContainerStat, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	out := make([]ContainerStat, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	workers := containerStatsWorkers
	if workers > len(ids) {
		workers = len(ids)
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func() {
			defer wg.Done()
			for i := range jobs {
				id := ids[i]
				// 多引擎纳管时每个容器可能在别的端点（普通用户 rootless Podman / Kiri），
				// 按容器归属逐条取客户端；单引擎时与旧实现一致。
				cli, cerr := s.clientForRef(id)
				if cerr != nil {
					out[i] = ContainerStat{ID: id}
					continue
				}
				out[i] = sampleContainerStats(ctx, cli, id)
				_ = cli.Close()
			}
		}()
	}
	for i := range ids {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return out, nil
}

// sampleContainerStats 单容器采样：计算 CPU / 内存使用率并携带详情计数。
func sampleContainerStats(ctx context.Context, cli *client.Client, id string) ContainerStat {
	stat := ContainerStat{ID: id}
	resp, err := cli.ContainerStats(ctx, id, client.ContainerStatsOptions{
		IncludePreviousSample: true,
	})
	if err != nil {
		return stat
	}
	defer func() { _ = resp.Body.Close() }()
	var stats container.StatsResponse
	if err := json.NewDecoder(resp.Body).Decode(&stats); err != nil {
		return stat
	}
	stat.CPU = cpuPercent(&stats)
	stat.Mem = memPercent(&stats)
	stat.CPUTotalUsage = util.ToInt64FromUint64(stats.CPUStats.CPUUsage.TotalUsage)
	stat.SystemCPU = util.ToInt64FromUint64(stats.CPUStats.SystemUsage)
	stat.Cores = util.ToIntFromUint64(uint64(stats.CPUStats.OnlineCPUs))
	stat.MemUsage = util.ToInt64FromUint64(stats.MemoryStats.Usage)
	stat.MemCache = memCacheBytes(&stats)
	stat.MemLimit = util.ToInt64FromUint64(stats.MemoryStats.Limit)
	return stat
}

// memCacheBytes 取内存缓存字节数：cgroup v1 为 memory.stat 的 cache，
// v2 无 cache 键时回退 inactive_file（页缓存回收口径）。
func memCacheBytes(stats *container.StatsResponse) int64 {
	if v, ok := stats.MemoryStats.Stats[`cache`]; ok {
		return util.ToInt64FromUint64(v)
	}
	return util.ToInt64FromUint64(stats.MemoryStats.Stats[`inactive_file`])
}

// cpuPercent 由两份采样计算 CPU 使用率（%）。
// 公式与 docker stats 一致：cpuDelta / systemDelta * 在线核心数 * 100。
func cpuPercent(stats *container.StatsResponse) float64 {
	cur, pre := stats.CPUStats, stats.PreCPUStats
	cpuDelta := util.ToInt64FromUint64(cur.CPUUsage.TotalUsage) - util.ToInt64FromUint64(pre.CPUUsage.TotalUsage)
	systemDelta := util.ToInt64FromUint64(cur.SystemUsage) - util.ToInt64FromUint64(pre.SystemUsage)
	if cpuDelta <= 0 || systemDelta <= 0 {
		return 0
	}
	cores := int64(cur.OnlineCPUs)
	if cores <= 0 {
		cores = 1
	}
	return round2(float64(cpuDelta) / float64(systemDelta) * float64(cores) * 100)
}

// memPercent 计算内存使用率（%）。
func memPercent(stats *container.StatsResponse) float64 {
	if stats.MemoryStats.Limit <= 0 {
		return 0
	}
	return round2(float64(stats.MemoryStats.Usage) / float64(stats.MemoryStats.Limit) * 100)
}

// round2 保留两位小数。
func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}

// ContainerSize 容器磁盘占用（按需查询：守护进程侧统计较慢，不并入常规采样）。
type ContainerSize struct {
	ID         string `json:"id"`          // 容器 ID
	SizeRW     int64  `json:"size_rw"`     // 可写层大小（字节）
	SizeRootFs int64  `json:"size_rootfs"` // 含只读镜像层的总大小（字节）
}

// ContainerSize 查询单容器磁盘占用（inspect with size，按需调用）。
func (s *Service) ContainerSize(id string) (*ContainerSize, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := s.clientForRef(id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = cli.Close() }()
	res, err := cli.ContainerInspect(ctx, id, client.ContainerInspectOptions{Size: true})
	if err != nil {
		return nil, err
	}
	out := &ContainerSize{ID: res.Container.ID}
	if res.Container.SizeRw != nil {
		out.SizeRW = *res.Container.SizeRw
	}
	if res.Container.SizeRootFs != nil {
		out.SizeRootFs = *res.Container.SizeRootFs
	}
	return out, nil
}
