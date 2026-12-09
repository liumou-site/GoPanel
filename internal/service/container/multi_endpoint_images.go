// multi_endpoint_images.go 多引擎镜像列表聚合。
//
// Docker / Kiri / Podman / nerdctl 各自维护镜像存储，默认只看当前引擎会让
// 其他用户的 rootless 镜像凭空消失。这里与容器列表使用同一组 RuntimeTarget，
// 在每条镜像上标注 engine / owner / endpoint，并支持按 engine 过滤。
// LXC 的镜像语义由 lxcapi 独立实现，不混入 Docker 兼容镜像列表。
package container

import (
	"strings"
	"sync"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// ListImagesAggregated 聚合本机全部 Docker API 兼容引擎的镜像列表。
// endpoint 留空时聚合全部；指定 endpoint 时只查该引擎（供创建容器弹窗使用）。
// engine 为引擎类型过滤（docker / kiri / podman / nerdctl），留空不过滤。
func (s *Service) ListImagesAggregated(endpoint, name, dangling, engine string) ([]ImageItem, error) {
	if strings.Compare(strings.TrimSpace(endpoint), ``) != 0 {
		return s.ListImagesAt(endpoint, name, dangling)
	}
	targets, err := s.containerTargets()
	if err != nil {
		return nil, err
	}
	engine = strings.ToLower(strings.TrimSpace(engine))
	// 未显式指定引擎时，列表只展示设置里选中的默认引擎；指定 endpoint
	// （创建容器弹窗）与显式 engine 都不受该展示范围限制。
	if strings.Compare(engine, ``) == 0 {
		targets = filterRuntimeTargetsForDisplay(targets, ``)
	}
	results := make([]listImageTarget, len(targets))
	var wg sync.WaitGroup
	active := 0
	for i := range targets {
		// LXC 镜像不是 Docker API 语义，由单独的 LXC 镜像页处理。
		if strings.EqualFold(targets[i].Kind, `lxc`) {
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
			items, lerr := listImagesAtTarget(target, name, dangling)
			results[i] = listImageTarget{target: target, items: items, err: lerr}
		}(i)
	}
	wg.Wait()
	if active == 0 {
		return []ImageItem{}, nil
	}
	out := make([]ImageItem, 0, 128)
	success := 0
	var firstErr error
	for _, result := range results {
		if strings.Compare(result.target.Endpoint, ``) == 0 {
			continue
		}
		if result.err != nil {
			firstErr = firstErrOr(firstErr, result.err)
			logger.Warn(`聚合镜像列表时引擎不可用`,
				zap.String(`endpoint`, result.target.Endpoint), zap.Error(result.err))
			continue
		}
		success++
		for i := range result.items {
			item := result.items[i]
			item.Engine = result.target.Kind
			item.Owner = result.target.Owner
			item.Endpoint = result.target.Endpoint
			out = append(out, item)
		}
	}
	if success == 0 {
		return nil, firstErr
	}
	return out, nil
}

type listImageTarget struct {
	target EngineTarget
	items  []ImageItem
	err    error
}
