// compose_engine.go 编排项目的多引擎聚合与目标引擎解析。
//
// 编排与容器 / 镜像一致：列表可跨引擎聚合，但所有写操作必须落到明确的
// 引擎端点（同名项目可能同时存在于 Docker 与某个用户的 Podman）。
package container

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/util"

	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// composeTargetResult 单个引擎端点的编排列表结果。
type composeTargetResult struct {
	target RuntimeTarget
	items  []ComposeItem
	err    error
}

// ListComposeProjectsFiltered 聚合各引擎的编排项目；engine 为空表示全部。
// 单个引擎不可达只记日志，不阻断其余引擎的列表。
func (s *Service) ListComposeProjectsFiltered(engine string) ([]ComposeItem, error) {
	targets, err := s.composeTargets(engine)
	if err != nil {
		return nil, err
	}
	if len(targets) == 0 {
		return nil, errNoRuntimeTarget
	}
	results := make([]composeTargetResult, len(targets))
	var wg sync.WaitGroup
	for i := range targets {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			items, lerr := listComposeProjectsAt(targets[i])
			results[i] = composeTargetResult{target: targets[i], items: items, err: lerr}
		}(i)
	}
	wg.Wait()

	out := make([]ComposeItem, 0, len(targets)*4)
	var firstErr error
	success := 0
	for _, result := range results {
		if result.err != nil {
			firstErr = firstErrOr(firstErr, result.err)
			logger.Warn(`聚合编排列表时引擎不可用`,
				zap.String(`endpoint`, result.target.Endpoint), zap.Error(result.err))
			continue
		}
		success++
		out = append(out, result.items...)
	}
	if success == 0 && firstErr != nil {
		return nil, firstErr
	}
	out = s.appendCustomComposeProjects(out, targets)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt > out[j].CreatedAt
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// composeTargets 返回本次编排查询要覆盖的引擎端点；engine 非空时按类型过滤。
func (s *Service) composeTargets(engine string) ([]RuntimeTarget, error) {
	targets, err := s.containerTargets()
	if err != nil {
		return nil, err
	}
	engine = strings.ToLower(strings.TrimSpace(engine))
	if strings.Compare(engine, ``) == 0 {
		return targets, nil
	}
	out := make([]RuntimeTarget, 0, len(targets))
	for _, target := range targets {
		if strings.EqualFold(target.Kind, engine) {
			out = append(out, target)
		}
	}
	return out, nil
}

// appendCustomComposeProjects 补充面板自定义编排（有文件、可能没有容器）：
// 目录归属默认引擎，只挂在默认端点名下，避免在全部引擎视图里重复出现；
// 默认端点不在本次查询范围（例如只看 Podman）时不补充。
func (s *Service) appendCustomComposeProjects(items []ComposeItem, targets []RuntimeTarget) []ComposeItem {
	endpoint, _, err := ResolveEndpoint()
	if err != nil {
		return items
	}
	defaultTarget, ok := findTargetByEndpoint(targets, endpoint)
	if !ok {
		return items
	}
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		if strings.Compare(item.Endpoint, endpoint) == 0 {
			seen[item.Name] = struct{}{}
		}
	}
	scanned := scanCustomComposeProjects(seen)
	for i := range scanned {
		scanned[i].Engine = defaultTarget.Kind
		scanned[i].Owner = defaultTarget.Owner
		scanned[i].Endpoint = defaultTarget.Endpoint
	}
	return append(items, scanned...)
}

// findTargetByEndpoint 在目标集合里定位端点（规范化后比较）。
func findTargetByEndpoint(targets []RuntimeTarget, endpoint string) (RuntimeTarget, bool) {
	for _, target := range targets {
		if strings.Compare(target.Endpoint, endpoint) == 0 {
			return target, true
		}
	}
	return RuntimeTarget{}, false
}

// listComposeProjectsAt 查询单个引擎端点的编排项目并按引擎归属打标。
func listComposeProjectsAt(target RuntimeTarget) ([]ComposeItem, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := newClientAt(target.Endpoint)
	if err != nil {
		return nil, err
	}
	defer func() { _ = cli.Close() }()
	response, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return nil, err
	}
	// 编排容器同样登记端点：详情 / 终端 / 日志按容器 ID 路由时才能落到同一引擎。
	for _, c := range response.Items {
		rememberContainerEndpoint(target.Endpoint, c.ID)
	}
	items := accumulateComposeProjects(response.Items)
	for i := range items {
		items[i].Engine = target.Kind
		items[i].Owner = target.Owner
		items[i].Endpoint = target.Endpoint
		for _, cfg := range items[i].ConfigFiles {
			if util.WithinPanelWorkDir(cfg) {
				items[i].IsManaged = true
				break
			}
		}
	}
	return items, nil
}

// composeTarget 解析编排写操作的目标引擎（显式端点校验为本机候选）。
func composeTarget(requested string) (EngineTarget, error) {
	return resolveEngineTarget(requested)
}

// resolveCreateTarget 新建编排的目标引擎：显式端点优先；只给了引擎类型时
// 必须能唯一确定端点，多个同类型端点（多个 rootless 用户）要求先选中项目。
func (s *Service) resolveCreateTarget(endpoint, engine string) (EngineTarget, error) {
	if strings.Compare(strings.TrimSpace(endpoint), ``) != 0 {
		return composeTarget(endpoint)
	}
	engine = strings.ToLower(strings.TrimSpace(engine))
	if strings.Compare(engine, ``) == 0 {
		return composeTarget(``)
	}
	targets, err := s.composeTargets(engine)
	if err != nil {
		return EngineTarget{}, err
	}
	switch len(targets) {
	case 0:
		return EngineTarget{}, fmt.Errorf(`未找到可连接的 %s 引擎`, engine)
	case 1:
		return EngineTarget{Endpoint: targets[0].Endpoint, Kind: targets[0].Kind, Owner: targets[0].Owner}, nil
	default:
		return EngineTarget{}, fmt.Errorf(`检测到 %d 个 %s 引擎，请先选中该引擎下的编排项目再新建，以明确目标端点`, len(targets), engine)
	}
}
