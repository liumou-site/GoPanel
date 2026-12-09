package lxcapi

// bridges.go 宿主机桥接口探测（LXC 的“网络”就是宿主机的 Linux 桥）。
//
// Docker 的网络是引擎内部对象，LXC 没有这个概念：容器的网卡直接桥到
// 宿主机已有的 vmbr0 / lxcbr0 等桥接口上。所以面板在 LXC 引擎下的网络
// 列表应当展示宿主桥，并标注每个桥上接了几个容器。

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// HostBridge 宿主机上一个桥接口的状态。
type HostBridge struct {
	Name string `json:"name"`
	MAC  string `json:"mac"`
	MTU  int    `json:"mtu"`
	// State 网卡运行状态（up / down / unknown），取自 operstate。
	State string `json:"state"`
	// IPv4 桥上的 IPv4 地址（CIDR）。
	IPv4 []string `json:"ipv4"`
	// ContainerCount 使用该桥作为网卡 link 的容器数量。
	ContainerCount int `json:"container_count"`
	// Containers 使用该桥的容器名，便于直接定位。
	Containers []string `json:"containers"`
	// DefaultRoute 桥上是否承载默认路由（创建容器时优先推荐）。
	DefaultRoute bool `json:"default_route"`
}

// HostBridges 列出宿主机全部 Linux 桥接口及其容器占用情况。
func HostBridges() ([]HostBridge, error) {
	entries, err := os.ReadDir(`/sys/class/net`)
	if err != nil {
		return nil, fmt.Errorf(`读取网卡列表失败: %w`, err)
	}
	ipv4 := bridgeIPv4Map()
	defaultRoute := hostDefaultRouteBridge()
	usage := bridgeUsage()
	bridges := make([]HostBridge, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		iface := filepath.Join(`/sys/class/net`, name)
		if _, err := os.Stat(filepath.Join(iface, `bridge`)); err != nil {
			continue // 不是桥接口
		}
		if dockerManagedBridge(name, len(usage[name])) {
			continue
		}
		bridge := HostBridge{
			Name:           name,
			MAC:            readSysText(filepath.Join(iface, `address`)),
			MTU:            readSysInt(filepath.Join(iface, `mtu`)),
			State:          readSysText(filepath.Join(iface, `operstate`)),
			IPv4:           ipv4[name],
			ContainerCount: len(usage[name]),
			Containers:     usage[name],
			DefaultRoute:   strings.Compare(defaultRoute, name) == 0,
		}
		if bridge.IPv4 == nil {
			bridge.IPv4 = []string{}
		}
		if bridge.Containers == nil {
			bridge.Containers = []string{}
		}
		bridges = append(bridges, bridge)
	}
	return bridges, nil
}

// readSysText 读取 sysfs 单值文本。
func readSysText(path string) string {
	// #nosec G304 -- 固定 sysfs 路径，name 来自 /sys/class/net 目录项。
	b, err := os.ReadFile(path)
	if err != nil {
		return ``
	}
	return strings.TrimSpace(string(b))
}

func readSysInt(path string) int {
	n, err := strconv.Atoi(readSysText(path))
	if err != nil {
		return 0
	}
	return n
}

// bridgeIPv4Map 借用 `ip -o -4 addr show` 一次性取回所有接口的 IPv4 地址。
//
// sysfs 不提供地址信息，用一条命令比逐接口 ioctl 简单可靠；命令缺失时
// 返回空表，列表仍能显示桥与容器占用，只是没有地址。
func bridgeIPv4Map() map[string][]string {
	out := map[string][]string{}
	// #nosec G204 -- 固定命令与参数，无用户输入。
	data, err := exec.Command(`ip`, `-o`, `-4`, `addr`, `show`).Output()
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		// 形如：2: vmbr0    inet 192.168.1.1/24 brd ...
		name := strings.TrimSuffix(fields[1], `:`)
		for i := 2; i+1 < len(fields); i++ {
			if strings.Compare(fields[i], `inet`) == 0 {
				out[name] = append(out[name], fields[i+1])
				break
			}
		}
	}
	return out
}

// hostDefaultRouteBridge 找出承载默认路由的接口，作为创建容器的推荐桥。
func hostDefaultRouteBridge() string {
	// #nosec G204 -- 固定命令与参数。
	data, err := exec.Command(`ip`, `-o`, `-4`, `route`, `show`, `default`).Output()
	if err != nil {
		return ``
	}
	fields := strings.Fields(string(data))
	for i := 0; i+1 < len(fields); i++ {
		if strings.Compare(fields[i], `dev`) == 0 {
			return fields[i+1]
		}
	}
	return ``
}

// bridgeUsage 统计每个桥接了哪些容器。
//
// PVE 的容器（pct / lxcnetaddbr）配置里没有 lxc.net.*.link，veth 由 up 脚本
// 直接挂到桥（通常是 vmbr0）上，所以以桥的 brif 成员反查容器 veth 对端为准；
// 配置里显式写了 link 的容器也一并计入，覆盖未运行容器与自定义配置。
func bridgeUsage() map[string][]string {
	usage := map[string][]string{}
	// 1) 显式 link 配置
	names, err := listNames(true)
	if err == nil {
		for _, name := range names {
			cfg := readContainerConfig(name)
			for _, net := range cfg.nets {
				link := strings.TrimSpace(net[`link`])
				if strings.Compare(link, ``) != 0 {
					usage[link] = appendUnique(usage[link], name)
				}
			}
		}
	}
	// 2) 运行中容器：按 veth 对端名反查桥成员
	pairToName := vethPairMap()
	bridges, err := os.ReadDir(`/sys/class/net`)
	if err != nil {
		return usage
	}
	for _, entry := range bridges {
		bridge := entry.Name()
		members, err := os.ReadDir(filepath.Join(`/sys/class/net`, bridge, `brif`))
		if err != nil {
			continue
		}
		for _, member := range members {
			if name, ok := pairToName[member.Name()]; ok {
				usage[bridge] = appendUnique(usage[bridge], name)
			}
		}
	}
	return usage
}

// vethPairMap 从容器配置里建立「宿主机 veth 名 → 容器名」映射。
func vethPairMap() map[string]string {
	out := map[string]string{}
	names, err := listNames(true)
	if err != nil {
		return out
	}
	for _, name := range names {
		cfg := readContainerConfig(name)
		for _, net := range cfg.nets {
			if pair := strings.TrimSpace(net[`veth.pair`]); strings.Compare(pair, ``) != 0 {
				out[pair] = name
			}
		}
	}
	return out
}

// appendUnique 追加去重的容器名，保持稳定顺序。
func appendUnique(list []string, name string) []string {
	for _, item := range list {
		if strings.Compare(item, name) == 0 {
			return list
		}
	}
	return append(list, name)
}

// dockerManagedBridge 判断桥是否由 Docker 创建（docker0 / br-<12 位容器网段 ID>）。
// 这些桥属于 Docker 网络，出现在 LXC 网络视图里只会造成误解；仍有 LXC 容器
// 接在上面时保留，避免漏掉真实占用。
func dockerManagedBridge(name string, containers int) bool {
	if containers > 0 {
		return false
	}
	if strings.Compare(name, `docker0`) == 0 {
		return true
	}
	if !strings.HasPrefix(name, `br-`) {
		return false
	}
	suffix := strings.TrimPrefix(name, `br-`)
	if len(suffix) != 12 {
		return false
	}
	for _, r := range suffix {
		if !strings.ContainsRune(`0123456789abcdef`, r) {
			return false
		}
	}
	return true
}
