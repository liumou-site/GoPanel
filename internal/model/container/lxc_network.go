// lxc_network.go LXC 创建容器的宿主网卡模型。
//
// “网卡”在 LXC 创建场景里有两种来源：Linux 桥接口走 veth，物理网卡走
// macvlan。两者都属于宿主网络资源，这里只放跨层展示的数据结构，探测与
// 创建逻辑由 lxcapi 服务负责。
package container

// 宿主网卡类型。
const (
	HostInterfaceKindBridge   = `bridge`
	HostInterfaceKindPhysical = `physical`
)

// LXCHostInterface 宿主机可供 LXC 容器使用的网卡 / 桥接口。
type LXCHostInterface struct {
	Name string `json:"name"`
	// Kind bridge / physical；bridge 使用 veth，physical 使用 macvlan。
	Kind           string   `json:"kind"`
	MAC            string   `json:"mac"`
	MTU            int      `json:"mtu"`
	State          string   `json:"state"`
	IPv4           []string `json:"ipv4"`
	ContainerCount int      `json:"container_count"`
	Containers     []string `json:"containers"`
	DefaultRoute   bool     `json:"default_route"`
	// Recommended 是否为当前推荐的宿主接入点（通常是有地址的默认桥）。
	Recommended bool   `json:"recommended"`
	Engine      string `json:"engine,omitempty"`
	Owner       string `json:"owner,omitempty"`
	Endpoint    string `json:"endpoint,omitempty"`
}
