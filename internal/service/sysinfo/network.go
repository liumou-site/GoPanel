package sysinfo

import (
	"net"
	"strings"
)

// defaultIPProbe 探测默认出口 IP 的目标地址（UDP 不产生实际流量）
const defaultIPProbe = `223.5.5.5:53`

// network 采集本机 IPv4 地址、默认出口 IP 与对应网卡
func network() ([]IP, string, string) {
	list := make([]IP, 0, 4)
	ifaces, err := net.Interfaces()
	if err != nil {
		return list, ``, ``
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		virtual := isVirtualNIC(iface.Name)
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ip, ok := ipv4(addr)
			if !ok {
				continue
			}
			list = append(list, IP{NIC: iface.Name, Address: ip, Virtual: virtual})
		}
	}
	defaultIP, nic := defaultRouteIP()
	if strings.Compare(defaultIP, ``) == 0 && len(list) > 0 {
		defaultIP, nic = list[0].Address, list[0].NIC
	}
	return list, defaultIP, nic
}

// virtualNICMarkers 虚拟网卡的名称特征（前缀或包含匹配）。
//
// 覆盖容器（docker / podman / k8s CNI）、网桥、虚拟化与 VPN 隧道等常见形态；
// 这类网卡地址对「本机地址」展示是噪音（一个跑着十几个容器的宿主机能把卡片
// 撑出几十行 veth），采集时打上 Virtual 标记由前端决定是否展示。
var virtualNICMarkers = []string{
	`docker`, `br-`, `veth`, `podman`, `lxc`, `nerdctl`, `virbr`, `vnet`, // 容器 / 网桥 / libvirt
	`cni`, `calico`, `flannel`, `cilium`, `weave`, `kube`, // k8s CNI
	`tun`, `tap`, `wg`, `tailscale`, `zt`, `gretap`, `vti`, // VPN / 隧道
	`dummy`, `ifb`, `vmnet`, `vboxnet`, `vport`, // 虚拟设备
}

// isVirtualNIC 按网卡名特征判断是否虚拟网卡（docker0 / veth* / br-* / tun* 等）。
// 物理口命名（eth / ens / eno / enp / wlan）不含上述特征，恒为 false。
func isVirtualNIC(name string) bool {
	lower := strings.ToLower(name)
	for _, m := range virtualNICMarkers {
		if strings.HasPrefix(lower, m) || strings.Contains(lower, `-`+m) {
			return true
		}
	}
	return false
}

// ipv4 从网卡地址中提取 IPv4（非 IPv4 返回 false）
func ipv4(addr net.Addr) (string, bool) {
	var ip net.IP
	switch v := addr.(type) {
	case *net.IPNet:
		ip = v.IP
	case *net.IPAddr:
		ip = v.IP
	default:
		return ``, false
	}
	if ip == nil || ip.To4() == nil {
		return ``, false
	}
	return ip.To4().String(), true
}

// defaultRouteIP 通过 UDP 连接探测默认出口 IP，并回查其所在网卡
func defaultRouteIP() (string, string) {
	conn, err := net.Dial(`udp`, defaultIPProbe)
	if err != nil {
		return ``, ``
	}
	defer func() { _ = conn.Close() }()
	addr, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok || addr.IP == nil || addr.IP.IsLoopback() {
		return ``, ``
	}
	ip := addr.IP.String()
	if ifaces, err := net.Interfaces(); err == nil {
		for _, iface := range ifaces {
			addrs, err := iface.Addrs()
			if err != nil {
				continue
			}
			for _, a := range addrs {
				if cur, ok := ipv4(a); ok && strings.Compare(cur, ip) == 0 {
					return ip, iface.Name
				}
			}
		}
	}
	return ip, ``
}
