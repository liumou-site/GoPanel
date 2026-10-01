// stats.go 容器资源使用率统计（CPU / 内存）。
//
// 利用 Docker 引擎的 IncludePreviousSample 一次取两份采样，
// 由守护进程按 1 秒间隔采集前一采样，前端无需轮询即可拿到 CPU 增量。
package docker

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

// ContainerStat 单容器资源使用率（百分比，保留两位小数）。
type ContainerStat struct {
	ID  string  `json:"id"`  // 容器 ID
	CPU float64 `json:"cpu"` // CPU 使用率（%）
	Mem float64 `json:"mem"` // 内存使用率（%）
}

// ContainerStats 批量查询容器资源使用率（CPU/内存百分比）。
//
// 使用 IncludePreviousSample 让守护进程采集两份采样，计算 CPU 增量；
// 容器已停止或引擎暂未返回数据时按 0 处理，不中断整体结果。
// 各容器并行采样（守护进程内部各自间隔 1s 采集两针），整体耗时约为单容器耗时。
func (s *Service) ContainerStats(ids []string) ([]ContainerStat, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return nil, err
	}
	out := make([]ContainerStat, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func(i int, id string) {
			defer wg.Done()
			cpu, mem := sampleContainerStats(ctx, cli, id)
			out[i] = ContainerStat{ID: id, CPU: cpu, Mem: mem}
		}(i, id)
	}
	wg.Wait()
	return out, nil
}

// sampleContainerStats 单容器采样并计算 CPU / 内存使用率。
func sampleContainerStats(ctx context.Context, cli *client.Client, id string) (cpuPct, memPct float64) {
	resp, err := cli.ContainerStats(ctx, id, client.ContainerStatsOptions{
		IncludePreviousSample: true,
	})
	if err != nil {
		return 0, 0
	}
	defer resp.Body.Close()
	var stats container.StatsResponse
	if err := json.NewDecoder(resp.Body).Decode(&stats); err != nil {
		return 0, 0
	}
	return cpuPercent(&stats), memPercent(&stats)
}

// cpuPercent 由两份采样计算 CPU 使用率（%）。
// 公式与 docker stats 一致：cpuDelta / systemDelta * 在线核心数 * 100。
func cpuPercent(stats *container.StatsResponse) float64 {
	cur, pre := stats.CPUStats, stats.PreCPUStats
	cpuDelta := int64(cur.CPUUsage.TotalUsage) - int64(pre.CPUUsage.TotalUsage)
	systemDelta := int64(cur.SystemUsage) - int64(pre.SystemUsage)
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
