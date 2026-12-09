package container

import (
	"strings"
	"sync"

	"github.com/moby/moby/client"
)

var containerEndpointIndex sync.Map

func rememberContainerEndpoint(endpoint, id string) {
	if strings.Compare(id, ``) == 0 {
		return
	}
	containerEndpointIndex.Store(id, endpoint)
}

// resetContainerEndpointIndex 清空归属索引（测试与引擎切换后调用）。
func resetContainerEndpointIndex() {
	containerEndpointIndex.Range(func(key, _ any) bool {
		containerEndpointIndex.Delete(key)
		return true
	})
}

// endpointForContainer 查询已登记的容器归属端点（未登记返回空串）。
func endpointForContainer(ref string) string {
	if value, ok := containerEndpointIndex.Load(ref); ok {
		if endpoint, ok := value.(string); ok {
			return endpoint
		}
	}
	return ``
}

// clientForRef 按容器引用（ID / 名称）选择它所属引擎的客户端。
//
// 单引擎时与旧实现完全一致，不额外 inspect；多引擎时先查列表登记的归属索引，
// 未登记的（例如从别的页面直接调接口）再逐个端点 inspect 定位。
func (s *Service) clientForRef(ref string) (*client.Client, error) {
	targets, err := s.containerTargets()
	if err != nil {
		return nil, err
	}
	if len(targets) == 1 {
		return newClientAt(targets[0].Endpoint)
	}
	if endpoint := endpointForContainer(ref); strings.Compare(endpoint, ``) != 0 {
		for _, target := range targets {
			if strings.Compare(target.Endpoint, endpoint) == 0 {
				return newClientAt(target.Endpoint)
			}
		}
	}
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	var lastErr error
	var found *client.Client
	var foundEndpoint string
	for _, target := range targets {
		cli, cerr := newClientAt(target.Endpoint)
		if cerr != nil {
			lastErr = cerr
			continue
		}
		if _, ierr := cli.ContainerInspect(ctx, ref, client.ContainerInspectOptions{}); ierr != nil {
			// 未命中的端点也必须关闭客户端，否则按名称解析多引擎目标时
			// 每个请求都会漏掉若干个连接。
			_ = cli.Close()
			lastErr = ierr
			continue
		}
		if found != nil {
			_ = cli.Close()
			_ = found.Close()
			return nil, errAmbiguousContainerRef
		}
		found, foundEndpoint = cli, target.Endpoint
	}
	if found != nil {
		rememberContainerEndpoint(foundEndpoint, ref)
		return found, nil
	}
	if lastErr == nil {
		lastErr = errTargetNotFound
	}
	return nil, lastErr
}

var errTargetNotFound = &targetNotFoundError{}

type targetNotFoundError struct{}

func (*targetNotFoundError) Error() string { return `容器不存在或所在引擎不可用` }

// listTarget 单个端点的列表结果。
