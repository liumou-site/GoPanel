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
	"strconv"
	"strings"
	"sync"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"

	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// RuntimeTarget 一个参与容器纳管的引擎端点。
type RuntimeTarget struct {
	Endpoint string // 引擎端点（unix:///... 或 tcp://...）
	Kind     string // docker / kiri / podman / nerdctl / lxc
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

// ListRuntimeTargets 暴露本次容器纳管覆盖的引擎端点（默认引擎在前）。
// 供服务管理 / 网站目标探测等跨模块在一次请求内复用同一套端点选择策略。
func ListRuntimeTargets() ([]RuntimeTarget, error) {
	return Svc.containerTargets()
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
	if strings.Compare(strings.TrimSpace(os.Getenv(`DOCKER_HOST`)), ``) != 0 {
		return nil // 显式 DOCKER_HOST：定向调试，不聚合
	}
	cfg := containersettings.RuntimeGet()
	candidates := containersettings.AvailableEngines(cfg.Endpoint)
	out := make([]RuntimeTarget, 0, len(candidates))
	for _, candidate := range candidates {
		if strings.Compare(candidate.Endpoint, primary) == 0 {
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
	// 已知默认 socket 的归属以地址为准：即使上层设置里的 kind 写错，
	// 也不能把 Docker 容器标成 LXC。
	if catalogKind, ok := containersettings.CatalogKindOfEndpoint(endpoint); ok {
		kind = catalogKind
	}
	owner := containersettings.OwnerOfEndpoint(endpoint)
	return RuntimeTarget{Endpoint: endpoint, Kind: kind, Owner: owner}
}

// containerEndpointIndex 容器 ID → 端点：列表时登记，后续操作用它直接路由。
type listTarget struct {
	target RuntimeTarget
	items  []ContainerItem
	err    error
}

// listContainersAggregated 聚合全部引擎的容器列表（默认引擎顺序在前）。
func (s *Service) listContainersAggregated(all bool, status string) ([]ContainerItem, []DegradedTarget, error) {
	targets, err := s.containerTargets()
	if err != nil {
		return nil, nil, err
	}
	if len(targets) == 0 {
		return nil, nil, errNoRuntimeTarget
	}
	return aggregateContainerTargets(targets, all, status)
}

// listContainersForDisplay 按列表展示范围聚合容器：显式 engine 只查该引擎；
// 未指定时按「默认显示引擎」配置收敛，避免前端选了 Kiri 还去探测 Docker。
func (s *Service) listContainersForDisplay(all bool, status, engine string) ([]ContainerItem, []DegradedTarget, error) {
	targets, err := s.containerTargets()
	if err != nil {
		return nil, nil, err
	}
	if len(targets) == 0 {
		return nil, nil, errNoRuntimeTarget
	}
	targets = filterRuntimeTargetsForDisplay(targets, engine)
	return aggregateContainerTargets(targets, all, status)
}

// filterRuntimeTargetsForDisplay 收敛列表查询的引擎端点：
// 显式 engine 优先，按类型精确匹配；未指定时使用设置里的 visible_engines。
func filterRuntimeTargetsForDisplay(targets []RuntimeTarget, engine string) []RuntimeTarget {
	engine = strings.ToLower(strings.TrimSpace(engine))
	if strings.Compare(engine, ``) != 0 {
		out := make([]RuntimeTarget, 0, len(targets))
		for _, target := range targets {
			if strings.EqualFold(target.Kind, engine) {
				out = append(out, target)
			}
		}
		return out
	}
	return filterRuntimeTargetsByVisible(targets, containersettings.RuntimeGet().VisibleEngines)
}

// filterRuntimeTargetsByVisible 按默认显示引擎集合收敛端点；空集合表示全部。
func filterRuntimeTargetsByVisible(targets []RuntimeTarget, visible []string) []RuntimeTarget {
	if len(visible) == 0 {
		return targets
	}
	allowed := make(map[string]bool, len(visible))
	for _, kind := range visible {
		allowed[strings.ToLower(strings.TrimSpace(kind))] = true
	}
	out := make([]RuntimeTarget, 0, len(targets))
	for _, target := range targets {
		if allowed[strings.ToLower(target.Kind)] {
			out = append(out, target)
		}
	}
	return out
}

// aggregateContainerTargets 并发聚合给定端点，单个失败只降级不阻断整体。
func aggregateContainerTargets(targets []RuntimeTarget, all bool, status string) ([]ContainerItem, []DegradedTarget, error) {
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
	degraded := make([]DegradedTarget, 0, len(results))
	success := 0
	var firstErr error
	for _, result := range results {
		if result.err != nil {
			firstErr = firstErrOr(firstErr, result.err)
			logger.Warn(`聚合容器列表时引擎不可用`,
				zap.String(`endpoint`, result.target.Endpoint), zap.Error(result.err))
			degraded = append(degraded, DegradedTarget{
				Endpoint: result.target.Endpoint, Kind: result.target.Kind,
				Owner: result.target.Owner, Reason: result.err.Error(),
			})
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
	if success == 0 && firstErr != nil {
		return nil, degraded, firstErr
	}
	return out, degraded, nil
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
	if strings.Compare(status, ``) != 0 {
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
		if v := c.Labels[`gopanel.id`]; strings.Compare(v, ``) != 0 {
			if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
				item.ContainerID = id
			}
		}
		item.CPUCores = parseOptionalInt(c.Labels[containerdata.LabelLXCCPUCores])
		item.MemoryBytes = parseOptionalI64(c.Labels[containerdata.LabelLXCMemoryBytes])
		item.MemorySwapBytes = parseOptionalI64(c.Labels[containerdata.LabelLXCMemorySwapBytes])
		item.Ports = portSummary(c.Ports)
		items = append(items, item)
	}
	return items, nil
}

// parseOptionalInt / parseOptionalI64 解析 LXC 资源标签；非法或空值返回 0。
func parseOptionalInt(v string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(v))
	return n
}

func parseOptionalI64(v string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	return n
}
