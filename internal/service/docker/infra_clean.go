// infra_clean.go 网络 / 卷清理：未使用候选筛选与批量删除。
package docker

import (
	"context"
	"strings"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"

	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// 清理对象类型。
const (
	CleanKindNetwork = "network" // 网络
	CleanKindVolume  = "volume"  // 卷
)

// predefineNetworks Docker 自带网络，系统占用不可清理。
var predefineNetworks = map[string]bool{
	"bridge": true,
	"host":   true,
	"none":   true,
}

// CleanInfraItem 未使用网络 / 卷候选。
type CleanInfraItem struct {
	ID         string `json:"id"`         // 删除标识：网络用 ID，卷用名称
	Name       string `json:"name"`       // 名称
	Driver     string `json:"driver"`     // 驱动
	Scope      string `json:"scope"`      // 作用域（local / swarm / global）
	Created    int64  `json:"created"`    // 创建时间戳（秒）
	SizeBytes  int64  `json:"size_bytes"` // 磁盘占用（字节；卷由 system df 补齐，未知为 -1）
	Mountpoint string `json:"mountpoint"` // 宿主机挂载点（仅卷）
}

// InfraCleanResult 网络 / 卷批量清理结果。
type InfraCleanResult struct {
	Deleted int      `json:"deleted"` // 成功删除数
	Failed  int      `json:"failed"`  // 失败数
	Errors  []string `json:"errors"`  // 逐条失败原因
}

// ListCleanInfra 查询未使用网络 / 卷候选（kind 见 CleanKind 常量）。
func (s *Service) ListCleanInfra(kind string) ([]CleanInfraItem, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return nil, err
	}
	if kind == CleanKindVolume {
		return listCleanVolumes(ctx, cli)
	}
	return listCleanNetworks(ctx, cli)
}

// CleanInfra 按标识批量删除网络 / 卷，逐条记录成功与失败。
func (s *Service) CleanInfra(kind string, ids []string) (InfraCleanResult, error) {
	res := InfraCleanResult{}
	for _, id := range ids {
		if err := s.RemoveInfra(kind, id); err != nil {
			res.Failed++
			res.Errors = append(res.Errors, id+": "+err.Error())
			continue
		}
		res.Deleted++
	}
	return res, nil
}

// RemoveInfra 删除单个网络或卷（网络按 ID，卷按名称）。
func (s *Service) RemoveInfra(kind, id string) error {
	ctx, cancel := withTimeout(actionTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return err
	}
	if kind == CleanKindVolume {
		if _, err := cli.VolumeRemove(ctx, id, client.VolumeRemoveOptions{}); err != nil {
			logger.Error(`删除卷失败`, zap.String(`name`, id), zap.Error(err))
			return err
		}
		logger.Info(`删除卷成功`, zap.String(`name`, id))
		return nil
	}
	if _, err := cli.NetworkRemove(ctx, id, client.NetworkRemoveOptions{}); err != nil {
		logger.Error(`删除网络失败`, zap.String(`id`, id), zap.Error(err))
		return err
	}
	logger.Info(`删除网络成功`, zap.String(`id`, id))
	return nil
}

// listCleanNetworks 返回未被任何容器使用的自定义网络：删除接口自带占用检查，
// 由 Docker 只回「未使用」的网络（内置网络与 ingress/swarm 网络另行排除）。
func listCleanNetworks(ctx context.Context, cli *client.Client) ([]CleanInfraItem, error) {
	result, err := cli.NetworkList(ctx, client.NetworkListOptions{})
	if err != nil {
		logger.Error(`查询网络列表失败`, zap.Error(err))
		return nil, err
	}
	items := make([]CleanInfraItem, 0, len(result.Items))
	for i := range result.Items {
		n := &result.Items[i]
		if isPredefineNetwork(n.Name, n.Ingress, n.Scope) {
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

// listCleanVolumes 返回未被任何容器引用的卷；用量取自 system df（卷列表接口不带用量）。
func listCleanVolumes(ctx context.Context, cli *client.Client) ([]CleanInfraItem, error) {
	result, err := cli.VolumeList(ctx, client.VolumeListOptions{
		Filters: client.Filters{}.Add("dangling", "true"),
	})
	if err != nil {
		logger.Error(`查询卷列表失败`, zap.Error(err))
		return nil, err
	}
	usage := volumeUsageBySize(ctx, cli)
	items := make([]CleanInfraItem, 0, len(result.Items))
	for i := range result.Items {
		v := &result.Items[i]
		items = append(items, CleanInfraItem{
			ID:         v.Name,
			Name:       v.Name,
			Driver:     v.Driver,
			Scope:      v.Scope,
			SizeBytes:  usage[v.Name],
			Mountpoint: v.Mountpoint,
		})
	}
	return items, nil
}

// volumeUsageBySize 用 system df 的卷用量建「卷名 → 字节数」索引（取不到时返回空表）。
func volumeUsageBySize(ctx context.Context, cli *client.Client) map[string]int64 {
	out := map[string]int64{}
	du, err := cli.DiskUsage(ctx, client.DiskUsageOptions{Volumes: true})
	if err != nil {
		logger.Error(`查询卷用量失败`, zap.Error(err))
		return out
	}
	for i := range du.Volumes.Items {
		item := &du.Volumes.Items[i]
		if item.UsageData == nil {
			continue
		}
		out[item.Name] = item.UsageData.Size
	}
	return out
}

// isPredefineNetwork 判断网络是否为 Docker 自带（bridge/host/none、ingress、
// swarm 范围）：这些网络属系统占用，不列入清理候选。
func isPredefineNetwork(name string, ingress bool, scope string) bool {
	if ingress || scope == "swarm" {
		return true
	}
	for predefined := range predefineNetworks {
		if strings.EqualFold(name, predefined) {
			return true
		}
	}
	return false
}
