// multi_endpoint_infra.go 网络 / 卷等多引擎只读列表的通用聚合。
//
// 容器与镜像各自有聚合入口，网络与卷的结构完全同构：同一组 RuntimeTarget、
// 同样的可见引擎过滤、单端点失败降级、每条打 engine/owner/endpoint 归属。
// 这里把这段并发骨架收敛成一份，避免两处实现各走各的口径。
package container

import (
	"fmt"
	"strings"
	"sync"
)

// infraTargetResult 单个端点的采集结果。
type infraTargetResult[T any] struct {
	target EngineTarget
	items  []T
	err    error
}

// aggregateInfraTargets 聚合全部 Docker 兼容引擎的只读列表。
//
// endpoint 非空时只查该引擎（创建 / 详情弹窗按目标端点加载）；engine 非空时
// 按引擎类型精确过滤；两者都为空时按设置里的 VisibleEngines 收敛展示范围。
// 单个端点失败只记入 DegradedTarget，全部失败才返回错误。
type infraAggregateParams[T any] struct {
	svc      *Service
	endpoint string
	engine   string
	collect  func(EngineTarget) ([]T, error)
	mark     func(*T, EngineTarget)
}

func aggregateInfraTargets[T any](in infraAggregateParams[T]) ([]T, []DegradedTarget, error) {
	if strings.Compare(strings.TrimSpace(in.endpoint), ``) != 0 {
		target, err := resolveEngineTarget(in.endpoint)
		if err != nil {
			return nil, nil, err
		}
		if !IsDockerCompatibleKind(target.Kind) {
			return nil, nil, fmt.Errorf(`引擎 %s 不支持该资源类型`, target.Kind)
		}
		items, err := in.collect(target)
		if err != nil {
			return nil, nil, err
		}
		for i := range items {
			in.mark(&items[i], target)
		}
		return items, nil, nil
	}
	targets, err := in.svc.containerTargets()
	if err != nil {
		return nil, nil, err
	}
	engine := strings.ToLower(strings.TrimSpace(in.engine))
	if strings.Compare(engine, ``) == 0 {
		targets = filterRuntimeTargetsForDisplay(targets, ``)
	}
	results := make([]infraTargetResult[T], len(targets))
	var wg sync.WaitGroup
	active := 0
	for i := range targets {
		if !IsDockerCompatibleKind(targets[i].Kind) {
			continue
		}
		if strings.Compare(engine, ``) != 0 && !strings.EqualFold(targets[i].Kind, engine) {
			continue
		}
		active++
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			target := EngineTarget{
				Endpoint: targets[i].Endpoint,
				Kind:     targets[i].Kind,
				Owner:    targets[i].Owner,
			}
			items, cerr := in.collect(target)
			results[i] = infraTargetResult[T]{target: target, items: items, err: cerr}
		}(i)
	}
	wg.Wait()
	out := make([]T, 0, 128)
	degraded := make([]DegradedTarget, 0)
	var firstErr error
	for _, result := range results {
		if strings.Compare(result.target.Endpoint, ``) == 0 {
			continue
		}
		if result.err != nil {
			firstErr = firstErrOr(firstErr, result.err)
			degraded = append(degraded, DegradedTarget{
				Endpoint: result.target.Endpoint,
				Kind:     result.target.Kind,
				Owner:    result.target.Owner,
				Reason:   result.err.Error(),
			})
			continue
		}
		for i := range result.items {
			item := result.items[i]
			in.mark(&item, result.target)
			out = append(out, item)
		}
	}
	if active > 0 && len(out) == 0 && len(degraded) == active && firstErr != nil {
		return nil, degraded, firstErr
	}
	return out, degraded, nil
}
