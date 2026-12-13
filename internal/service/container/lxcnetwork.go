// lxcnetwork.go LXC 引擎的网络视图：宿主机桥接口。
//
// Docker 的网络是引擎内部对象（可创建 / 删除 / 修改子网），LXC 没有这个
// 概念：容器网卡直接桥到宿主机已有的 Linux 桥（vmbr0 / lxcbr0 / br0）。
// 面板在 LXC 引擎下只做只读展示，创建与变更仍由宿主机网络设置完成。
package container

import (
	"errors"
	"strings"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
	"cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"
)

// errNotLXCEngine 仅在 LXC 引擎下可用的宿主桥视图被其它引擎调用。
var errNotLXCEngine = errors.New(`当前容器引擎不是 LXC，宿主机桥接口视图不可用`)

// LXCBridgeItem 宿主机桥接口（LXC 网络视图的明细项）。
type LXCBridgeItem struct {
	Name           string   `json:"name"`            // 桥接口名（vmbr0 / lxcbr0）
	MAC            string   `json:"mac"`             // 桥 MAC
	MTU            int      `json:"mtu"`             // 最大传输单元
	State          string   `json:"state"`           // 运行状态（up / down）
	IPv4           []string `json:"ipv4"`            // 桥上的 IPv4 地址（CIDR）
	ContainerCount int      `json:"container_count"` // 接在该桥上的容器数
	Containers     []string `json:"containers"`      // 接在该桥上的容器名
	DefaultRoute   bool     `json:"default_route"`   // 是否承载默认路由（推荐桥）
	Engine         string   `json:"engine,omitempty"`
	Owner          string   `json:"owner,omitempty"`
	Endpoint       string   `json:"endpoint,omitempty"`
}

// ListLXCNetworkInterfaces 查询创建 LXC 容器可用的宿主网卡（桥 + 物理网卡）。
func (s *Service) ListLXCNetworkInterfaces() ([]containerdata.LXCHostInterface, error) {
	target, err := resolveEngineTarget(``)
	if err != nil {
		return nil, err
	}
	return listLXCNetworkInterfacesAtTarget(target)
}

// listLXCNetworkInterfacesAtTarget 读取宿主网卡并补齐引擎归属；只允许 LXC 引擎调用。
func listLXCNetworkInterfacesAtTarget(target EngineTarget) ([]containerdata.LXCHostInterface, error) {
	if !strings.EqualFold(target.Kind, settingsdata.KindLXC) {
		return nil, errNotLXCEngine
	}
	rows, err := lxcapi.HostNetworkInterfaces()
	if err != nil {
		return nil, err
	}
	items := make([]containerdata.LXCHostInterface, 0, len(rows))
	for _, row := range rows {
		items = append(items, containerdata.LXCHostInterface{
			Name:           row.Name,
			Kind:           row.Kind,
			MAC:            row.MAC,
			MTU:            row.MTU,
			State:          row.State,
			IPv4:           row.IPv4,
			ContainerCount: row.ContainerCount,
			Containers:     row.Containers,
			DefaultRoute:   row.DefaultRoute,
			Recommended:    row.Recommended,
			Engine:         target.Kind,
			Owner:          target.Owner,
			Endpoint:       target.Endpoint,
		})
	}
	return items, nil
}

// ListLXCBridges 查询宿主机桥接口（LXC 引擎下的“网络”视图）。
func (s *Service) ListLXCBridges() ([]LXCBridgeItem, error) {
	target, err := resolveEngineTarget(``)
	if err != nil {
		return nil, err
	}
	return listLXCBridgesAtTarget(target)
}

// listLXCBridgesAtTarget 读取宿主机桥并补齐引擎归属；只允许 LXC 引擎调用。
func listLXCBridgesAtTarget(target EngineTarget) ([]LXCBridgeItem, error) {
	if !strings.EqualFold(target.Kind, settingsdata.KindLXC) {
		return nil, errNotLXCEngine
	}
	bridges, err := lxcapi.HostBridges()
	if err != nil {
		return nil, err
	}
	items := make([]LXCBridgeItem, 0, len(bridges))
	for _, b := range bridges {
		items = append(items, LXCBridgeItem{
			Name:           b.Name,
			MAC:            b.MAC,
			MTU:            b.MTU,
			State:          b.State,
			IPv4:           b.IPv4,
			ContainerCount: b.ContainerCount,
			Containers:     b.Containers,
			DefaultRoute:   b.DefaultRoute,
			Engine:         target.Kind,
			Owner:          target.Owner,
			Endpoint:       target.Endpoint,
		})
	}
	return items, nil
}

// InspectLXCNetwork 检查宿主机桥的 IP / DHCP / 转发 / NAT 是否齐备。
func (s *Service) InspectLXCNetwork(opt lxcapi.NetworkCreateOptions) (lxcapi.NetworkStatus, error) {
	target, err := resolveEngineTarget(``)
	if err != nil {
		return lxcapi.NetworkStatus{}, err
	}
	if !strings.EqualFold(target.Kind, settingsdata.KindLXC) {
		return lxcapi.NetworkStatus{}, errNotLXCEngine
	}
	return lxcapi.InspectLXCNetwork(opt), nil
}

// EnsureLXCNetwork 创建或修复宿主机 LXC 网络（幂等）。
func (s *Service) EnsureLXCNetwork(opt lxcapi.NetworkCreateOptions) (lxcapi.NetworkStatus, error) {
	target, err := resolveEngineTarget(``)
	if err != nil {
		return lxcapi.NetworkStatus{}, err
	}
	if !strings.EqualFold(target.Kind, settingsdata.KindLXC) {
		return lxcapi.NetworkStatus{}, errNotLXCEngine
	}
	return lxcapi.EnsureLXCNetwork(opt)
}

// listLXCBridgeItems 把桥映射成通用网络列表项，供聚合网络接口使用。
// 保持 Docker 网络字段语义：Driver=bridge、Scope=host、ContainerCount 为接入容器数。
func listLXCBridgeItems() ([]NetworkItem, error) {
	bridges, err := lxcapi.HostBridges()
	if err != nil {
		return nil, err
	}
	items := make([]NetworkItem, 0, len(bridges))
	for _, b := range bridges {
		items = append(items, NetworkItem{
			ID:             b.Name,
			Name:           b.Name,
			Driver:         `bridge`,
			Scope:          `host`,
			Subnets:        b.IPv4,
			IPv4:           len(b.IPv4) > 0,
			IPv6:           false,
			Internal:       false,
			Attachable:     strings.EqualFold(b.State, `up`),
			Builtin:        b.DefaultRoute,
			ContainerCount: int64(b.ContainerCount),
			Created:        ``,
		})
	}
	return items, nil
}
