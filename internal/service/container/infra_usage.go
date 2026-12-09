// infra_usage.go 网络 / 卷列表的批量关联索引。
//
// 网络列表（network.Network）不带容器映射、卷列表不带用量，逐条 inspect 会
// 退化成 N+1 次引擎调用。这里改成「一次容器列表 + 一次 system df」：
//   - 容器列表同时得出网络接入容器数与卷引用容器；
//   - system df 给出卷的占用空间与引用计数。
//
// 任一统计失败只告警并让对应字段停在哨兵值 statUnknown（前端显示「未统计」），
// 列表本身照常返回 —— 不能因为一条统计把整个列表打空。
package container

import (
	"context"
	"sort"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/api/types/volume"
	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// statUnknown 统计不可用的哨兵值（前端据此显示「未统计」）。
const statUnknown int64 = -1

// VolumeContainer 正在使用某个卷的容器（卷详情「正在使用」表）。
type VolumeContainer struct {
	ID          string `json:"id"`          // 容器 ID
	Name        string `json:"name"`        // 容器名
	State       string `json:"state"`       // 容器状态（running/exited 等）
	Destination string `json:"destination"` // 卷在容器内的挂载路径
	ReadOnly    bool   `json:"read_only"`   // 是否只读挂载
}

// infraIndex 一次容器枚举得到的关联索引（loaded=false 表示统计不可用）。
type infraIndex struct {
	loaded        bool
	networkCounts map[string]int               // 网络名 → 接入容器数
	volumeRefs    map[string][]VolumeContainer // 卷名 → 引用容器
}

// emptyInfraIndex 统计不可用时的空索引（字段全部按未知处理）。
func emptyInfraIndex() *infraIndex {
	return &infraIndex{
		networkCounts: map[string]int{},
		volumeRefs:    map[string][]VolumeContainer{},
	}
}

// loadInfraIndex 枚举全部容器构造索引（失败降级为空索引，列表照常返回）。
func loadInfraIndex(ctx context.Context, cli *client.Client) *infraIndex {
	result, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		logger.Warn(`统计网络接入容器数与卷引用失败，列表按未统计展示`, zap.Error(err))
		return emptyInfraIndex()
	}
	return buildInfraIndex(result.Items)
}

// buildInfraIndex 由容器摘要构造索引（纯函数，单测覆盖匹配规则）。
func buildInfraIndex(items []container.Summary) *infraIndex {
	idx := emptyInfraIndex()
	idx.loaded = true
	for i := range items {
		c := &items[i]
		state := string(c.State)
		if c.NetworkSettings != nil && networkEndpointActive(state) {
			for netName := range c.NetworkSettings.Networks {
				if strings.Compare(netName, ``) != 0 {
					idx.networkCounts[netName]++
				}
			}
		}
		for _, m := range c.Mounts {
			if strings.Compare(string(m.Type), string(mount.TypeVolume)) != 0 || strings.Compare(m.Name, ``) == 0 {
				continue
			}
			idx.volumeRefs[m.Name] = append(idx.volumeRefs[m.Name], VolumeContainer{
				ID:          c.ID,
				Name:        containerSummaryName(c),
				State:       state,
				Destination: m.Destination,
				ReadOnly:    !m.RW,
			})
		}
	}
	for _, refs := range idx.volumeRefs {
		sort.Slice(refs, func(i, j int) bool { return refs[i].Name < refs[j].Name })
	}
	return idx
}

// networkEndpointActive 判断容器是否仍有网络端点：容器停止后 Docker 会断开
// 端点，而容器摘要的 NetworkSettings 仍保留配置 —— 只统计运行中的容器，
// 口径与 `docker network inspect` 的 Containers 一致。
func networkEndpointActive(state string) bool {
	switch state {
	case `running`, `paused`, `restarting`:
		return true
	}
	return false
}

// containerSummaryName 取容器名并去掉 Docker 返回的前导斜杠。
func containerSummaryName(c *container.Summary) string {
	if len(c.Names) == 0 {
		return ``
	}
	return strings.TrimPrefix(c.Names[0], `/`)
}

// loadVolumeUsage 用 system df 建「卷名 → 用量」索引（失败返回空表）。
func loadVolumeUsage(ctx context.Context, cli *client.Client) map[string]VolumeUsage {
	out := map[string]VolumeUsage{}
	du, err := cli.DiskUsage(ctx, client.DiskUsageOptions{Volumes: true, Verbose: true})
	if err != nil {
		logger.Warn(`统计卷占用失败（列表按未统计展示）`, zap.Error(err))
		return out
	}
	for i := range du.Volumes.Items {
		item := &du.Volumes.Items[i]
		if item.UsageData == nil {
			continue
		}
		out[item.Name] = VolumeUsage{RefCount: item.UsageData.RefCount, Size: item.UsageData.Size}
	}
	return out
}

// buildNetworkItem 构造网络列表项：内置标识 + 接入容器数（统计不可用时为 -1）。
func buildNetworkItem(n *network.Summary, idx *infraIndex) NetworkItem {
	count := statUnknown
	if idx.loaded {
		count = int64(idx.networkCounts[n.Name])
	}
	return NetworkItem{
		ID:             n.ID,
		Name:           n.Name,
		Driver:         n.Driver,
		Scope:          n.Scope,
		Subnets:        networkSubnetTexts(n.IPAM.Config),
		IPv4:           n.EnableIPv4,
		IPv6:           n.EnableIPv6,
		Internal:       n.Internal,
		Attachable:     n.Attachable,
		Builtin:        isBuiltinNetwork(n.Name),
		ContainerCount: count,
		Created:        formatTime(n.Created),
	}
}

// buildVolumeItem 构造卷列表项：用量与引用容器数（统计不可用时保持 -1）。
func buildVolumeItem(v *volume.Volume, idx *infraIndex, usage map[string]VolumeUsage) VolumeItem {
	item := VolumeItem{
		Name:       v.Name,
		Driver:     v.Driver,
		Mountpoint: v.Mountpoint,
		CreatedAt:  v.CreatedAt,
		Labels:     kvStrings(v.Labels),
		SizeBytes:  statUnknown,
		RefCount:   statUnknown,
	}
	if u, ok := usage[v.Name]; ok {
		item.SizeBytes, item.RefCount = u.Size, u.RefCount
	}
	// 引用计数以容器列表为准（system df 取不到时也能判断「使用中」）
	if idx.loaded {
		item.InUse = len(idx.volumeRefs[v.Name]) > 0
		item.InUseKnown = true
		if item.RefCount < 0 {
			item.RefCount = int64(len(idx.volumeRefs[v.Name]))
		}
	} else {
		// 容器列表取不到时退到 system df 的引用数；两样都没有就是「不知道」，
		// 不能拿 -1 当 0 说「未使用」——那会把在用卷显示成未使用。
		item.InUse = item.RefCount > 0
		item.InUseKnown = item.RefCount >= 0
	}
	return item
}

// isBuiltinNetwork 判断网络是否为 Docker 自带（bridge/host/none）：这类网络
// 不可删除、也不该改配置，列表上用「内置」标签提示并禁用对应操作。
func isBuiltinNetwork(name string) bool {
	return predefineNetworks[strings.ToLower(name)]
}
