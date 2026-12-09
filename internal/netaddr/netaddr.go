// Package netaddr 拼「面板访问地址」：把本机网卡 IPv4 与监听端口组合成完整 URL。
//
// 安装完成后（install.sh -install / gopanel -install）只有一行
// 「访问面板：http://<本机IP>:12395」——占位符要用户自己换成实际 IP，
// 而多网卡机器（云主机内网 + 公网弹性 IP、Docker 网桥、虚拟网卡）本来就
// 不知道该用哪个。本包遍历本机所有非回环网卡的 IPv4（容器/云主机实测，
// 见 internal/service/sysinfo/network.go 的同类采集），逐个拼成可直接粘贴
// 的完整 URL，并单列一条回环地址（SSH 端口转发 / 反代场景用）。
//
// 只做拼接与排序，不探测端口是否真的在监听：调用点都在「刚启动服务」之后，
// 成功与否以启动结果为准，本包的失败一律降级为少列几条地址。
package netaddr

import (
	"net"
	"sort"
	"strconv"
	"strings"
)

// 回环地址（面板默认监听 0.0.0.0/::，本机可用）
const loopback = "127.0.0.1"

// HostBaseURL 按主机名与端口拼站点前缀（`http://<hostname>:<port>`）。
//
// 供「要在前缀之后再挂路径」的场景使用（如安全入口的 `#/<随机路径>`）：
// 调用方拿到的是单个前缀字符串，再拼路径时不必自己判断主机名是否可用、
// 端口是否合法。主机名为空回退回环地址，端口非法回退默认端口。
func HostBaseURL(host string, port int) string {
	return HostBaseURLProto(host, port, false)
}

// HostBaseURLProto 同 HostBaseURL，https 为 true 时用 https 协议头
// （面板直出 TLS 时排障命令打印的入口地址不能给成 http://）。
func HostBaseURLProto(host string, port int, https bool) string {
	if host = strings.TrimSpace(host); strings.Compare(host, "") == 0 {
		host = loopback
	}
	if port <= 0 || port > 65535 {
		port = defaultPort
	}
	proto := "http"
	if https {
		proto = "https"
	}
	return proto + "://" + hostport(host, port)
}

// URLs 返回指向本机管理后台的访问地址列表（按可用性排序，去重）。
//
// site 为空时按 port 拼 http://<ip>:<port>；site 非空（如
// https://panel.example.com）时直接返回该地址——域名 / 反代部署下网卡 IP
// 拼出来的地址一律不对，不该给用户错误暗示。
func URLs(site string, port int) []string {
	return URLsProto(site, port, false)
}

// URLsProto 同 URLs，https 为 true 时空 site 拼出的地址用 https 协议
// （面板直出 TLS 时安装完成提示 / 排障命令要给出正确的协议头）。
func URLsProto(site string, port int, https bool) []string {
	if site = strings.TrimSpace(site); strings.Compare(site, "") != 0 {
		return []string{site}
	}
	hosts := Hosts()
	out := make([]string, 0, len(hosts))
	for _, ip := range hosts {
		out = append(out, FormatProto(https, ip, port))
	}
	return out
}

// Hosts 返回本机可用于访问面板的 IPv4 地址列表：
// 各网卡的地址在前（按网卡名排序，网卡名相同按地址排序），回环地址在末，
// 去重后返回。无任何可用地址时返回回环地址，保证至少有一条可粘贴的地址。
// 返回顺序即打印顺序，条目归属于哪块网卡由调用方按地址自行判断。
func Hosts() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return []string{loopback}
	}
	type entry struct {
		nic string
		ip  string
	}
	entries := make([]entry, 0, 4)
	seen := map[string]bool{}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ip := ipv4(addr)
			if strings.Compare(ip, "") == 0 || seen[ip] {
				continue
			}
			seen[ip] = true
			entries = append(entries, entry{nic: iface.Name, ip: ip})
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		if strings.Compare(entries[i].nic, entries[j].nic) != 0 {
			return entries[i].nic < entries[j].nic
		}
		return entries[i].ip < entries[j].ip
	})
	out := make([]string, 0, len(entries)+1)
	for _, e := range entries {
		out = append(out, e.ip)
	}
	if !seen[loopback] {
		out = append(out, loopback)
	}
	return out
}

// Format 把 IP 与端口拼成访问 URL；端口取配置默认值，端口非法时按默认端口拼。
func Format(ip string, port int) string {
	return FormatProto(false, ip, port)
}

// FormatProto 同 Format，https 为 true 时用 https 协议头。
func FormatProto(https bool, ip string, port int) string {
	proto := "http"
	if https {
		proto = "https"
	}
	if port <= 0 || port > 65535 {
		return proto + "://" + hostport(ip, defaultPort)
	}
	return proto + "://" + hostport(ip, port)
}

// defaultPort 与 config.DefaultPort 一致。此处独立成常量：本包只拼地址、
// 不读配置，internal/config 又是 app 层的依赖，引过来会把小事放大。
const defaultPort = 12395

// hostport 拼接 host:port，IPv6 地址按 URL 规范加方括号（本包目前只产出
// IPv4，保留这条路径以免后续扩展时产出 %3A 这类被转义的地址）。
func hostport(ip string, port int) string {
	if strings.Contains(ip, ":") {
		return "[" + ip + "]:" + strconv.Itoa(port)
	}
	return ip + ":" + strconv.Itoa(port)
}

// ipv4 从网卡地址中提取 IPv4 字符串（非 IPv4 / 未指定地址返回空串）。
func ipv4(addr net.Addr) string {
	var ip net.IP
	switch v := addr.(type) {
	case *net.IPNet:
		ip = v.IP
	case *net.IPAddr:
		ip = v.IP
	default:
		return ""
	}
	if ip == nil || ip.IsUnspecified() {
		return ""
	}
	if v4 := ip.To4(); v4 != nil {
		return v4.String()
	}
	return ""
}
