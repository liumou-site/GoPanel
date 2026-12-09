// infra_clean.go 网络 / 卷 / 停止容器清理：候选筛选与批量删除。
package container

import (
	"context"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// 清理对象类型。
const (
	CleanKindContainer = "container" // 停止的容器
	CleanKindImage     = "image"     // 镜像（释放量按分层内容库统计）
	CleanKindNetwork   = "network"   // 网络
	CleanKindVolume    = "volume"    // 卷
)

// predefineNetworks Docker 自带网络，系统占用不可清理。
var predefineNetworks = map[string]bool{
	"bridge": true,
	"host":   true,
	"none":   true,
}

// CleanInfraItem 未使用网络 / 卷 / 停止容器候选。
type CleanInfraItem struct {
	ID         string `json:"id"`                   // 删除标识：容器/网络用 ID，卷用名称
	Name       string `json:"name"`                 // 名称
	Driver     string `json:"driver"`               // 驱动（容器为空）
	Scope      string `json:"scope"`                // 作用域（local / swarm / global；容器为空）
	Created    int64  `json:"created"`              // 创建时间戳（秒）
	SizeBytes  int64  `json:"size_bytes"`           // 磁盘占用（字节；卷清理候选不扫盘，恒为 -1 表示未统计）
	Mountpoint string `json:"mountpoint,omitempty"` // 宿主机挂载点（仅卷）
	Image      string `json:"image,omitempty"`      // 镜像（仅容器）
	Status     string `json:"status,omitempty"`     // 容器状态（仅容器，exited / created / dead）

	// 归属信息：聚合清理候选按行 endpoint 提交，删除时回到同一引擎。
	Engine   string `json:"engine,omitempty"`
	Owner    string `json:"owner,omitempty"`
	Endpoint string `json:"endpoint,omitempty"`
}

// CleanInfraListResult 聚合清理候选：degraded 为本轮不可达的引擎端点。
type CleanInfraListResult struct {
	Items    []CleanInfraItem `json:"items"`
	Degraded []DegradedTarget `json:"degraded,omitempty"`
}

// InfraCleanResult 网络 / 卷批量清理结果。
type InfraCleanResult struct {
	Deleted int      `json:"deleted"` // 成功删除数
	Failed  int      `json:"failed"`  // 失败数
	Errors  []string `json:"errors"`  // 逐条失败原因
}

// ListCleanInfra 查询清理候选（kind 见 CleanKind 常量）。
func (s *Service) ListCleanInfra(kind string) ([]CleanInfraItem, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return nil, err
	}
	defer func() { _ = cli.Close() }()
	switch kind {
	case CleanKindVolume:
		return listCleanVolumes(ctx, cli)
	case CleanKindContainer:
		return listCleanContainers(ctx, cli)
	}
	return listCleanNetworks(ctx, cli)
}

// ListCleanInfraAggregated 聚合全部 Docker 兼容引擎的网络 / 卷清理候选。
func (s *Service) ListCleanInfraAggregated(kind, engine string) ([]CleanInfraItem, []DegradedTarget, error) {
	return aggregateInfraTargets(infraAggregateParams[CleanInfraItem]{svc: s, engine: engine, collect: listCleanInfraAtTarget(kind), mark: markCleanInfraTarget})
}

// listCleanInfraAtTarget 把清理候选查询适配成聚合器的单端点采集函数。
func listCleanInfraAtTarget(kind string) func(EngineTarget) ([]CleanInfraItem, error) {
	return func(target EngineTarget) ([]CleanInfraItem, error) {
		ctx, cancel := withTimeout(queryTimeout)
		defer cancel()
		cli, err := target.client()
		if err != nil {
			return nil, err
		}
		defer func() { _ = cli.Close() }()
		if strings.Compare(kind, CleanKindVolume) == 0 {
			return listCleanVolumes(ctx, cli)
		}
		if strings.Compare(kind, CleanKindContainer) == 0 {
			return listCleanContainers(ctx, cli)
		}
		return listCleanNetworks(ctx, cli)
	}
}

// markCleanInfraTarget 给清理候选打归属，供任务按行 endpoint 删除。
func markCleanInfraTarget(item *CleanInfraItem, target EngineTarget) {
	item.Engine = target.Kind
	item.Owner = target.Owner
	item.Endpoint = target.Endpoint
}

// RemoveInfra 删除单个网络 / 卷 / 停止容器（容器/网络按 ID，卷按名称）。
// 容器不带 force：运行中 / 暂停中的容器由引擎拒绝，避免误删在用容器。
func (s *Service) RemoveInfra(kind, id string) error {
	return s.RemoveInfraAt(``, kind, id)
}

// RemoveInfraAt 在指定引擎端点上删除资源；endpoint 为空时使用默认引擎。
func (s *Service) RemoveInfraAt(endpoint, kind, id string) error {
	ctx, cancel := withTimeout(actionTimeout)
	defer cancel()
	target, err := resolveEngineTarget(endpoint)
	if err != nil {
		return err
	}
	cli, err := target.client()
	if err != nil {
		return err
	}
	defer func() { _ = cli.Close() }()
	if strings.Compare(kind, CleanKindVolume) == 0 {
		if _, err := cli.VolumeRemove(ctx, id, client.VolumeRemoveOptions{}); err != nil {
			logger.Error(`删除卷失败`, zap.String(`name`, id), zap.Error(err))
			return classifyVolumeError(err)
		}
		logger.Info(`删除卷成功`, zap.String(`name`, id))
		return nil
	}
	if strings.Compare(kind, CleanKindContainer) == 0 {
		if _, err := cli.ContainerRemove(ctx, id, client.ContainerRemoveOptions{}); err != nil {
			logger.Error(`删除容器失败`, zap.String(`id`, id), zap.Error(err))
			return err
		}
		logger.Info(`删除容器成功`, zap.String(`id`, id))
		return nil
	}
	if _, err := cli.NetworkRemove(ctx, id, client.NetworkRemoveOptions{}); err != nil {
		logger.Error(`删除网络失败`, zap.String(`id`, id), zap.Error(err))
		return err
	}
	logger.Info(`删除网络成功`, zap.String(`id`, id))
	return nil
}

// listCleanContainers 返回非运行状态的容器候选（exited / created / dead；
// 运行与暂停中的容器不列入，与引擎 ContainersPrune 的「仅停止容器」口径一致）。
func listCleanContainers(ctx context.Context, cli *client.Client) ([]CleanInfraItem, error) {
	result, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		logger.Error(`查询容器列表失败`, zap.Error(err))
		return nil, err
	}
	items := make([]CleanInfraItem, 0, len(result.Items))
	for i := range result.Items {
		c := &result.Items[i]
		if strings.Compare(string(c.State), `running`) == 0 || strings.Compare(string(c.State), `paused`) == 0 || strings.Compare(string(c.State), `restarting`) == 0 {
			continue
		}
		items = append(items, CleanInfraItem{
			ID:      c.ID,
			Name:    strings.TrimPrefix(c.Names[0], `/`),
			Created: c.Created,
			Image:   c.Image,
			Status:  string(c.State),
		})
	}
	return items, nil
}

// listCleanNetworks 返回未被任何容器接入的自定义网络。
//
// NetworkList 的摘要不带容器映射，不能只看网络名判断是否在用；候选必须
// 枚举一次全量容器，按容器实际接入的网络建索引后过滤。容器列表取不到时
// 直接报错，不降级成「全部网络都是候选」——那会把在用网络摆上清理台，
// 只靠删除接口兜底会让用户先看到候选、再收到一串删除失败。
func listCleanNetworks(ctx context.Context, cli *client.Client) ([]CleanInfraItem, error) {
	result, err := cli.NetworkList(ctx, client.NetworkListOptions{})
	if err != nil {
		logger.Error(`查询网络列表失败`, zap.Error(err))
		return nil, err
	}
	containers, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		logger.Error(`查询容器网络接入关系失败（无法判定未使用网络）`, zap.Error(err))
		return nil, err
	}
	idx := buildInfraIndex(containers.Items)
	items := make([]CleanInfraItem, 0, len(result.Items))
	for i := range result.Items {
		n := &result.Items[i]
		if isPredefineNetwork(n.Name, n.Ingress, n.Scope) {
			continue
		}
		if idx.networkCounts[n.Name] > 0 {
			continue
		}
		items = append(items, CleanInfraItem{
			ID:        n.ID,
			Name:      n.Name,
			Driver:    n.Driver,
			Scope:     n.Scope,
			Created:   n.Created.Unix(),
			SizeBytes: -1,
		})
	}
	return items, nil
}

// listCleanVolumes 返回未被任何容器引用的卷。
//
// 判定与卷列表（ListVolumes）同一口径：全量卷列表 + 一次容器全量列表建挂载
// 索引，索引里没有该卷即为「未使用」。**不**用引擎的 dangling 过滤：它是引擎
// 自己的引用计数，容器已删但计数没回收（残留引用）时卷会一直被当成「在用」，
// 于是列表显示「未使用」、清理候选却是空的（用户看到「扫了一遍什么都没有」）。
//
// 容器列表取不到时直接报错，不降级成「全部卷都是候选」——那会把在用卷摆上
// 清理台，只靠删除时引擎兜底是不可接受的默认行为。
func listCleanVolumes(ctx context.Context, cli *client.Client) ([]CleanInfraItem, error) {
	result, err := cli.VolumeList(ctx, client.VolumeListOptions{})
	if err != nil {
		logger.Error(`查询卷列表失败`, zap.Error(err))
		return nil, err
	}
	containers, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		logger.Error(`查询容器挂载关系失败（无法判定未使用卷）`, zap.Error(err))
		return nil, err
	}
	idx := buildInfraIndex(containers.Items)
	items := make([]CleanInfraItem, 0, len(result.Items))
	for i := range result.Items {
		v := &result.Items[i]
		if len(idx.volumeRefs[v.Name]) > 0 {
			continue
		}
		items = append(items, CleanInfraItem{
			ID:     v.Name,
			Name:   v.Name,
			Driver: v.Driver,
			Scope:  v.Scope,
			// 候选不再顺带扫 system df：那是一次全盘统计，只为给清理弹窗凑一列
			// 大小；大小由卷列表（前端带入）给出，清理后的实际释放量由任务侧测量。
			SizeBytes:  -1,
			Mountpoint: v.Mountpoint,
		})
	}
	return items, nil
}

// isPredefineNetwork 判断网络是否为 Docker 自带（bridge/host/none、ingress、
// swarm 范围）：这些网络属系统占用，不列入清理候选。
func isPredefineNetwork(name string, ingress bool, scope string) bool {
	if ingress || strings.EqualFold(scope, "swarm") {
		return true
	}
	for predefined := range predefineNetworks {
		if strings.EqualFold(name, predefined) {
			return true
		}
	}
	return false
}
