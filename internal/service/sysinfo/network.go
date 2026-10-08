package sysinfo

import "net"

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
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ip, ok := ipv4(addr)
			if !ok {
				continue
			}
			list = append(list, IP{NIC: iface.Name, Address: ip})
		}
	}
	defaultIP, nic := defaultRouteIP()
	if defaultIP == `` && len(list) > 0 {
		defaultIP, nic = list[0].Address, list[0].NIC
	}
	return list, defaultIP, nic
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
				if cur, ok := ipv4(a); ok && cur == ip {
					return ip, iface.Name
				}
			}
		}
	}
	return ip, ``
}
