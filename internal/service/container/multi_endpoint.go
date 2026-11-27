// multi_endpoint.go 多引擎容器列表聚合与容器归属路由。
//
// 一台机器上可能同时跑着 Docker、Kiri 服务、rootful Podman，以及普通用户自己的
// rootless Podman / 用户态 Kiri。面板只认一个默认引擎会让「别的用户跑的容器」
// 在列表里直接消失。这里把本机**全部可连引擎**的容器列表合并成一份，并在每条
// 数据上标注引擎类型与所属用户；对容器的后续操作（详情 / 日志 / 终端 / 启停 /
// 删除 / 重命名 / 提交 / 导出）再按容器 ID 路由回它真正的引擎端点。
//
// 显式指定 DOCKER_HOST 的环境变量视为「开发定向调试」：不做聚合，行为与旧版
// 完全一致（单测也依赖这一点保持 hermetic）。
package container

import (
	"os"
	"strings"
	"sync"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"

	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// RuntimeTarget 一个参与容器纳管的引擎端点。
type RuntimeTarget struct {
	Endpoint string // 引擎端点（unix:///... 或 tcp://...）
	Kind     string // docker / kiri / podman
	Owner    string // 端点所属宿主用户
}

// containerTargetsOverride 单测注入的端点集合（nil 表示走真实探测）。
var (
	targetsMu                sync.RWMutex
	containerTargetsOverride []RuntimeTarget
	targetsOverridden        bool
)

// SetContainerTargetsForTest 仅供单测指定聚合端点集合（传 nil 恢复真实探测）。
func SetContainerTargetsForTest(targets []RuntimeTarget) func() {
	targetsMu.Lock()
	old, oldSet := containerTargetsOverride, targetsOverridden
	containerTargetsOverride, targetsOverridden = targets, true
	targetsMu.Unlock()
	resetContainerEndpointIndex()
	return func() {
		targetsMu.Lock()
		containerTargetsOverride, targetsOverridden = old, oldSet
		targetsMu.Unlock()
		resetContainerEndpointIndex()
	}
}

// containerTargets 返回本次容器操作要覆盖的引擎端点集合（默认引擎在前）。
//
// 默认引擎未确定（多引擎并存且用户还没选择）时不再直接报错，而是把全部
// 可连引擎都列出来 —— 「看到所有用户的容器」本来就该先于「选默认引擎」。
func (s *Service) containerTargets() ([]RuntimeTarget, error) {
	targetsMu.RLock()
	override, overridden := containerTargetsOverride, targetsOverridden
	targetsMu.RUnlock()
	if overridden {
		return append([]RuntimeTarget(nil), override...), nil
	}

	primary, kind, err := ResolveEndpoint()
	if err == nil {
		out := []RuntimeTarget{newRuntimeTarget(primary, kind)}
		return append(out, extraRuntimeTargets(primary)...), nil
	}
	// 只有「多引擎未选择」才降级为全量聚合；非法端点等配置错误照旧透传。
	if !containersettings.RequiresEngineChoice() {
		return nil, err
	}
	cfg := containersettings.RuntimeGet()
	candidates := containersettings.AvailableEngines(cfg.Endpoint)
	if len(candidates) == 0 {
		return nil, err
	}
	out := make([]RuntimeTarget, 0, len(candidates))
	for _, candidate := range candidates {
		out = append(out, RuntimeTarget{
			Endpoint: candidate.Endpoint, Kind: candidate.Kind, Owner: candidate.Owner,
		})
	}
	return out, nil
}

// extraRuntimeTargets 除默认端点外，本机其他可连引擎（普通用户的 rootless 引擎）。
func extraRuntimeTargets(primary string) []RuntimeTarget {
	if strings.TrimSpace(os.Getenv(`DOCKER_HOST`)) != `` {
		return nil // 显式 DOCKER_HOST：定向调试，不聚合
	}
	cfg := containersettings.RuntimeGet()
	candidates := containersettings.AvailableEngines(cfg.Endpoint)
	out := make([]RuntimeTarget, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.Endpoint == primary {
			continue
		}
		out = append(out, RuntimeTarget{
			Endpoint: candidate.Endpoint, Kind: candidate.Kind, Owner: candidate.Owner,
		})
	}
	return out
}

// newRuntimeTarget 把端点补全为 RuntimeTarget（归属用户供列表标注）。
func newRuntimeTarget(endpoint, kind string) RuntimeTarget {
	owner := containersettings.OwnerOfEndpoint(endpoint)
	return RuntimeTarget{Endpoint: endpoint, Kind: kind, Owner: owner}
}

// containerEndpointIndex 容器 ID → 端点：列表时登记，后续操作用它直接路由。
var containerEndpointIndex sync.Map

func rememberContainerEndpoint(endpoint, id string) {
	if id == `` {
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
	if endpoint := endpointForContainer(ref); endpoint != `` {
		for _, target := range targets {
			if target.Endpoint == endpoint {
				return newClientAt(target.Endpoint)
			}
		}
	}
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	var lastErr error
	for _, target := range targets {
		cli, cerr := newClientAt(target.Endpoint)
		if cerr != nil {
			lastErr = cerr
			continue
		}
		if _, ierr := cli.ContainerInspect(ctx, ref, client.ContainerInspectOptions{}); ierr != nil {
			lastErr = ierr
			continue
		}
		rememberContainerEndpoint(target.Endpoint, ref)
		return cli, nil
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
type listTarget struct {
	target RuntimeTarget
	items  []ContainerItem
	err    error
}

// listContainersAggregated 聚合全部引擎的容器列表（默认引擎顺序在前）。
func (s *Service) listContainersAggregated(all bool, status string) ([]ContainerItem, error) {
	targets, err := s.containerTargets()
	if err != nil {
		return nil, err
	}
	if len(targets) == 0 {
		return nil, errNoRuntimeTarget
	}
	results := make([]listTarget, len(targets))
	var wg sync.WaitGroup
	for i := range targets {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			items, lerr := listContainersAt(targets[i], all, status)
			results[i] = listTarget{target: targets[i], items: items, err: lerr}
		}(i)
	}
	wg.Wait()

	out := make([]ContainerItem, 0, 64)
	success := 0
	var firstErr error
	for _, result := range results {
		if result.err != nil {
			firstErr = firstErrOr(firstErr, result.err)
			logger.Warn(`聚合容器列表时引擎不可用`,
				zap.String(`endpoint`, result.target.Endpoint), zap.Error(result.err))
			continue
		}
		success++
		for i := range result.items {
			item := result.items[i]
			item.Engine = result.target.Kind
			item.Owner = result.target.Owner
			rememberContainerEndpoint(result.target.Endpoint, item.ID)
			out = append(out, item)
		}
	}
	if success == 0 {
		return nil, firstErr
	}
	return out, nil
}

var errNoRuntimeTarget = &noRuntimeTargetError{}

type noRuntimeTargetError struct{}

func (*noRuntimeTargetError) Error() string { return `本机没有可用的容器引擎端点` }

// firstErrOr 记录第一个错误（后续错误只记日志，避免错误信息互相覆盖）。
func firstErrOr(current, next error) error {
	if current == nil {
		return next
	}
	return current
}

// listContainersAt 查询单个端点的容器列表并按名称过滤。
func listContainersAt(target RuntimeTarget, all bool, status string) ([]ContainerItem, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := newClientAt(target.Endpoint)
	if err != nil {
		return nil, err
	}
	defer func() { _ = cli.Close() }()
	opts := client.ContainerListOptions{All: all}
	if status != `` {
		opts.Filters = client.Filters{}.Add(`status`, status)
	}
	response, err := cli.ContainerList(ctx, opts)
	if err != nil {
		return nil, err
	}
	items := make([]ContainerItem, 0, len(response.Items))
	for _, c := range response.Items {
		item := ContainerItem{
			ID: c.ID, Image: c.Image, State: string(c.State), Status: c.Status, Created: c.Created,
		}
		if len(c.Names) > 0 {
			item.Name = strings.TrimPrefix(c.Names[0], `/`)
		}
		item.Ports = portSummary(c.Ports)
		items = append(items, item)
	}
	return items, nil
}

// ResetContainerRouting 引擎切换后清空容器归属索引（下个列表请求重建）。
func ResetContainerRouting() { resetContainerEndpointIndex() }
