// detail_infra.go 网络 / 卷详情的构造（纯函数，便于单测）。
package container

import (
	"fmt"
	"net/netip"
	"sort"
	"strings"

	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/api/types/volume"
)

// emptyNetworkDetail 空详情（nil 入参兜底；集合字段一律空切片，前端不用做 null 判断）。
func emptyNetworkDetail() *NetworkDetail {
	return &NetworkDetail{
		Subnets:     []NetworkSubnet{},
		IPAMOptions: []string{},
		Options:     []string{},
		Labels:      []string{},
		Containers:  []NetworkContainer{},
		SubnetStats: []NetworkSubnetStatus{},
	}
}

// emptyVolumeDetail 空详情（nil 入参兜底；用量沿用「未知」哨兵值）。
func emptyVolumeDetail() *VolumeDetail {
	return &VolumeDetail{
		Labels:     []string{},
		Options:    []string{},
		Status:     []string{},
		Containers: []VolumeContainer{},
		RefCount:   volumeUsageUnknown,
		Size:       volumeUsageUnknown,
	}
}

// buildNetworkDetail 由 network inspect 结果构造网络详情视图。
func buildNetworkDetail(n *network.Inspect) *NetworkDetail {
	if n == nil {
		return emptyNetworkDetail()
	}
	d := &NetworkDetail{
		ID:          n.ID,
		Name:        n.Name,
		Driver:      n.Driver,
		Scope:       n.Scope,
		Created:     formatTime(n.Created),
		IPv4:        n.EnableIPv4,
		IPv6:        n.EnableIPv6,
		Internal:    n.Internal,
		Attachable:  n.Attachable,
		Ingress:     n.Ingress,
		ConfigOnly:  n.ConfigOnly,
		ConfigFrom:  n.ConfigFrom.Network,
		IPAMDriver:  n.IPAM.Driver,
		Subnets:     buildSubnets(n.IPAM.Config),
		IPAMOptions: kvStrings(n.IPAM.Options),
		Options:     kvStrings(n.Options),
		Labels:      kvStrings(n.Labels),
		Containers:  buildNetworkContainers(n.Containers),
		SubnetStats: buildSubnetStats(n.Status),
	}
	return d
}

// buildSubnets 转换 IPAM 子网配置（保持 Docker 返回顺序，便于与状态表对照）。
func buildSubnets(cfgs []network.IPAMConfig) []NetworkSubnet {
	out := make([]NetworkSubnet, 0, len(cfgs))
	for i := range cfgs {
		c := &cfgs[i]
		out = append(out, NetworkSubnet{
			Subnet:  prefixString(c.Subnet),
			IPRange: prefixString(c.IPRange),
			Gateway: addrString(c.Gateway),
		})
	}
	return out
}

// buildNetworkContainers 摊平网络上的容器端点（map 键即容器 ID，按容器名排序）。
func buildNetworkContainers(items map[string]network.EndpointResource) []NetworkContainer {
	if len(items) == 0 {
		return []NetworkContainer{}
	}
	ids := make([]string, 0, len(items))
	for id := range items {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]NetworkContainer, 0, len(ids))
	for _, id := range ids {
		ep := items[id]
		out = append(out, NetworkContainer{
			ID:          id,
			Name:        ep.Name,
			EndpointID:  ep.EndpointID,
			IPv4Address: prefixString(ep.IPv4Address),
			IPv6Address: prefixString(ep.IPv6Address),
			MacAddress:  ep.MacAddress.String(),
		})
	}
	return out
}

// buildSubnetStats 摊平子网地址分配状态（按子网排序，保证多次返回顺序一致）。
func buildSubnetStats(status *network.Status) []NetworkSubnetStatus {
	if status == nil || len(status.IPAM.Subnets) == 0 {
		return []NetworkSubnetStatus{}
	}
	subnets := make([]netip.Prefix, 0, len(status.IPAM.Subnets))
	for prefix := range status.IPAM.Subnets {
		subnets = append(subnets, prefix)
	}
	sort.Slice(subnets, func(i, j int) bool { return subnets[i].String() < subnets[j].String() })
	out := make([]NetworkSubnetStatus, 0, len(subnets))
	for _, prefix := range subnets {
		st := status.IPAM.Subnets[prefix]
		out = append(out, NetworkSubnetStatus{
			Subnet:              prefixString(prefix),
			IPsInUse:            st.IPsInUse,
			DynamicIPsAvailable: st.DynamicIPsAvailable,
		})
	}
	return out
}

// prefixString 输出 netip.Prefix 文本（无效值返回空串）。
func prefixString(prefix netip.Prefix) string {
	if !prefix.IsValid() {
		return ``
	}
	return prefix.String()
}

// buildVolumeDetail 由 volume inspect 结果构造卷详情视图。
func buildVolumeDetail(v *volume.Volume) *VolumeDetail {
	if v == nil {
		return emptyVolumeDetail()
	}
	return &VolumeDetail{
		Name:       v.Name,
		Driver:     v.Driver,
		Scope:      v.Scope,
		Mountpoint: v.Mountpoint,
		CreatedAt:  v.CreatedAt,
		Labels:     kvStrings(v.Labels),
		Options:    kvStrings(v.Options),
		Status:     anyStrings(v.Status),
		RefCount:   volumeUsageUnknown,
		Size:       volumeUsageUnknown,
	}
}

// volumeUsageUnknown 用量未知（list 接口不带用量；system df 拿不到时的兜底值）。
const volumeUsageUnknown int64 = -1

// applyVolumeUsage 用 system df 的卷列表补齐用量（按卷名匹配，未命中保持未知）。
func applyVolumeUsage(d *VolumeDetail, items []volume.Volume) {
	if d == nil {
		return
	}
	for i := range items {
		item := &items[i]
		if strings.Compare(item.Name, d.Name) != 0 || item.UsageData == nil {
			continue
		}
		d.RefCount = item.UsageData.RefCount
		d.Size = item.UsageData.Size
		return
	}
}

// anyStrings 把驱动回报的任意值 map 渲染为排序后的 KEY=VALUE 列表。
func anyStrings(m map[string]any) []string {
	if len(m) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(m))
	for k, v := range m {
		out = append(out, k+`=`+anyString(v))
	}
	sort.Strings(out)
	return out
}

// anyString 把接口值渲染为紧凑文本（非字符串值走 fmt，避开 map 的无序输出）。
func anyString(v any) string {
	if v == nil {
		return ``
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}
