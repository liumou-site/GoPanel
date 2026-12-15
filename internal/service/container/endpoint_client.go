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
func (s *Service) clientForRef(ref string) (*client.Client, error) {
	cli, _, err := s.clientForRefTarget(ref)
	return cli, err
}

// clientForRefTarget 解析容器归属并返回客户端与该端点。
func (s *Service) clientForRefTarget(ref string) (*client.Client, RuntimeTarget, error) {
	target, err := s.resolveContainerTarget(ref)
	if err != nil {
		return nil, RuntimeTarget{}, err
	}
	cli, err := newClientAt(target.Endpoint)
	if err != nil {
		return nil, RuntimeTarget{}, err
	}
	return cli, target, nil
}

// NewClientForContainer 供跨模块按「容器名 / ID」取容器真实归属引擎的客户端。
//
// 数据库管理、服务管理等模块保存的只是容器名，不能在操作时使用「当前默认
// 引擎」——默认引擎切到 LXC 后，仍在 Docker 里运行的容器会全部「失联」。
// 返回的 target 同时带引擎类型与所属用户，供列表/表单展示引擎标签。
func NewClientForContainer(ref string) (*client.Client, RuntimeTarget, error) {
	return Svc.clientForRefTarget(ref)
}

// ResolveContainerTarget 解析容器真实归属的引擎端点（不创建客户端）。
func ResolveContainerTarget(ref string) (RuntimeTarget, error) {
	return Svc.resolveContainerTarget(ref)
}

// TargetByEndpoint 按端点查找运行时目标（用于已记录端点的精确路由）。
func TargetByEndpoint(endpoint string) (RuntimeTarget, error) {
	targets, err := Svc.containerTargets()
	if err != nil {
		return RuntimeTarget{}, err
	}
	for _, target := range targets {
		if strings.Compare(target.Endpoint, endpoint) == 0 {
			return target, nil
		}
	}
	return RuntimeTarget{}, errTargetNotFound
}

// resolveContainerTarget 按容器引用解析归属端点。
//
// 单引擎时与旧实现完全一致，不额外 inspect；多引擎时先查列表登记的归属
// 索引，未登记的（例如从别的页面直接调接口）再逐个端点 inspect 定位。
func (s *Service) resolveContainerTarget(ref string) (RuntimeTarget, error) {
	targets, err := s.containerTargets()
	if err != nil {
		return RuntimeTarget{}, err
	}
	if len(targets) == 0 {
		return RuntimeTarget{}, errNoRuntimeTarget
	}
	if len(targets) == 1 {
		return targets[0], nil
	}
	if endpoint := endpointForContainer(ref); strings.Compare(endpoint, ``) != 0 {
		for _, target := range targets {
			if strings.Compare(target.Endpoint, endpoint) == 0 {
				return target, nil
			}
		}
	}
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	var lastErr error
	var found RuntimeTarget
	var foundID string
	matched := false
	for _, target := range targets {
		cli, cerr := newClientAt(target.Endpoint)
		if cerr != nil {
			lastErr = cerr
			continue
		}
		info, ierr := cli.ContainerInspect(ctx, ref, client.ContainerInspectOptions{})
		// 未命中的端点也必须关闭客户端，否则按名称解析多引擎目标时
		// 每个请求都会漏掉若干个连接。
		_ = cli.Close()
		if ierr != nil {
			lastErr = ierr
			continue
		}
		if matched {
			// 同名容器存在于多个引擎：不登记归属，避免后续按名称误路由。
			return RuntimeTarget{}, errAmbiguousContainerRef
		}
		found, foundID, matched = target, info.Container.ID, true
	}
	if matched {
		rememberContainerEndpoint(found.Endpoint, ref)
		if foundID != `` {
			rememberContainerEndpoint(found.Endpoint, foundID)
		}
		return found, nil
	}
	if lastErr == nil {
		lastErr = errTargetNotFound
	}
	return RuntimeTarget{}, lastErr
}

var errTargetNotFound = &targetNotFoundError{}

type targetNotFoundError struct{}

func (*targetNotFoundError) Error() string { return `容器不存在或所在引擎不可用` }

// listTarget 单个端点的列表结果。
