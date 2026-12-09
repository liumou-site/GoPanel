// aggregate_counts.go 首页容器引擎 / 容器 / 镜像统计。
//
// 首页原先只读默认引擎的概览缓存，其他用户级引擎（Kiri / Podman）的容器和
// 镜像不会出现在统计里。这里按 containerTargets 并发采集每个端点的 Info，
// 汇总全部引擎的容器与镜像数量，并单独给出引擎总数与可用数。
package container

import (
	"fmt"
	"strings"
	"sync"

	"cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// AggregateCounts 全部容器引擎的资源合计（首页统计卡片用）。
type EngineAggregate struct {
	Engines           int // 纳管的引擎端点数
	Available         int // Info 采集成功的端点数
	Containers        int // 容器总数
	ContainersRunning int // 运行中容器数
	Images            int // 镜像数量
}

// engineCount 单个端点的采集结果。
type engineCount struct {
	counts EngineAggregate
	err    error
}

// AggregateCounts 并发采集全部引擎端点的容器 / 镜像计数。
//
// 单个端点失败只记日志并计入「不可用」，不影响其余引擎的合计；
// 端点集合本身不可用（无引擎 / 配置错误）时返回错误，由首页置零降级。
func (s *Service) AggregateCounts() (*EngineAggregate, error) {
	targets, err := s.containerTargets()
	if err != nil {
		return nil, err
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf(`未发现可用容器引擎`)
	}
	out := &EngineAggregate{Engines: len(targets)}
	results := make([]engineCount, len(targets))
	var wg sync.WaitGroup
	for i := range targets {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = countAtTarget(targets[i])
		}(i)
	}
	wg.Wait()
	for i, res := range results {
		if res.err != nil {
			logger.Warn(`采集容器引擎统计失败，已跳过该端点`,
				zap.String(`endpoint`, targets[i].Endpoint),
				zap.String(`kind`, targets[i].Kind),
				zap.Error(res.err))
			continue
		}
		out.Available++
		out.Containers += res.counts.Containers
		out.ContainersRunning += res.counts.ContainersRunning
		out.Images += res.counts.Images
	}
	return out, nil
}

// countAtTarget 采集单个端点的容器 / 运行中 / 镜像数量。
//
// LXC 适配桥的 /images/json 恒为空（镜像由 lxcapi 独立管理），因此镜像数
// 直接取 lxcapi.ListImages，保证首页「镜像」与 LXC 镜像页口径一致。
func countAtTarget(target RuntimeTarget) engineCount {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := newClientAt(target.Endpoint)
	if err != nil {
		return engineCount{err: err}
	}
	defer func() { _ = cli.Close() }()
	info, err := cli.Info(ctx, client.InfoOptions{})
	if err != nil {
		return engineCount{err: err}
	}
	counts := EngineAggregate{
		Containers:        info.Info.Containers,
		ContainersRunning: info.Info.ContainersRunning,
		Images:            info.Info.Images,
	}
	if strings.EqualFold(target.Kind, `lxc`) {
		images, ierr := lxcapi.ListImages()
		if ierr != nil {
			logger.Warn(`读取 LXC 镜像统计失败，镜像数按 0 计`, zap.Error(ierr))
		} else {
			counts.Images = len(images)
		}
	}
	return engineCount{counts: counts}
}
