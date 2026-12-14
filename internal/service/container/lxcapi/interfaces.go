// interfaces.go 宿主机可接入 LXC 的网卡探测：Linux 桥与物理网卡。
//
// 桥接口用于 veth，物理网卡用于 macvlan。Docker 管理的桥、容器 veth、
// 回环与其它虚拟接口不会出现在创建容器的下拉列表里。

package lxcapi

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// HostInterface 宿主机上一个可供 LXC 容器接入的网卡或桥接口。
type HostInterface struct {
	Name string `json:"name"`
	// Kind bridge / physical。bridge 走 veth，physical 走 macvlan。
	Kind string `json:"kind"`
	MAC  string `json:"mac"`
	MTU  int    `json:"mtu"`
	// State 网卡运行状态（up / down / unknown）；桥取管理态，物理网卡取 operstate。
	State string `json:"state"`
	// IPv4 网卡上的 IPv4 地址（CIDR）。
	IPv4 []string `json:"ipv4"`
	// ContainerCount 使用该网卡作为网卡 link 的容器数量。
	ContainerCount int `json:"container_count"`
	// Containers 使用该网卡的容器名，便于直接定位。
	Containers []string `json:"containers"`
	// DefaultRoute 网卡上是否承载默认路由（创建容器时优先推荐）。
	DefaultRoute bool `json:"default_route"`
	// Recommended 是否为当前推荐接入点（只标记默认 Linux 桥）。
	Recommended bool `json:"recommended"`
}

// HostNetworkInterfaces 列出宿主机可接入 LXC 的网卡：Linux 桥 + 物理网卡。
func HostNetworkInterfaces() ([]HostInterface, error) {
	entries, err := os.ReadDir(`/sys/class/net`)
	if err != nil {
		return nil, fmt.Errorf(`读取网卡列表失败: %w`, err)
	}
	ipv4 := bridgeIPv4Map()
	defaultRoute := hostDefaultRouteBridge()
	usage := bridgeUsage()
	recommendedBridge := defaultBridge()
	interfaces := make([]HostInterface, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		iface := filepath.Join(`/sys/class/net`, name)
		_, bridgeErr := os.Stat(filepath.Join(iface, `bridge`))
		isBridge := bridgeErr == nil
		if isBridge {
			if dockerManagedBridge(name, len(usage[name])) {
				continue
			}
		} else if !physicalInterface(name, iface) {
			continue
		}
		kind := `physical`
		if isBridge {
			kind = `bridge`
		}
		state := readSysText(filepath.Join(iface, `operstate`))
		if isBridge {
			// 空桥没有 carrier，operstate 恒为 down；桥是否启用看管理态。
			state = bridgeAdminState(name)
		}
		row := HostInterface{
			Name:           name,
			Kind:           kind,
			MAC:            readSysText(filepath.Join(iface, `address`)),
			MTU:            readSysInt(filepath.Join(iface, `mtu`)),
			State:          state,
			IPv4:           ipv4[name],
			ContainerCount: len(usage[name]),
			Containers:     usage[name],
			DefaultRoute:   strings.Compare(defaultRoute, name) == 0,
			Recommended:    isBridge && strings.Compare(recommendedBridge, name) == 0,
		}
		if row.IPv4 == nil {
			row.IPv4 = []string{}
		}
		if row.Containers == nil {
			row.Containers = []string{}
		}
		interfaces = append(interfaces, row)
	}
	return interfaces, nil
}

// physicalInterface 判断是否为物理以太网卡；虚拟接口不作为 macvlan 上行。
func physicalInterface(name, iface string) bool {
	for _, prefix := range []string{`lo`, `veth`, `docker`, `br-`, `virbr`, `tap`, `tun`, `wg`} {
		if strings.HasPrefix(name, prefix) {
			return false
		}
	}
	if strings.Compare(readSysText(filepath.Join(iface, `type`)), `1`) != 0 {
		return false
	}
	info, err := os.Stat(filepath.Join(iface, `device`))
	if err != nil {
		return false
	}
	return info.IsDir()
}
