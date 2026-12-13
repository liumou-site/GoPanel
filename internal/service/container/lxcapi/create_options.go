package lxcapi

// create_options.go 定义 LXC 容器创建参数（对齐 PVE pct create / POST
// nodes/{node}/lxc 的字段语义），并做统一归一化与参数校验。
//
// PVE 与直接 lxc-create 的差别主要在两点：一是创建前必须拿到完整的资源、
// 主机名、网络与 DNS 参数并逐项预检；二是创建完成不等于可用，必须确认容器
// 真正进入 RUNNING。本文件只负责参数，预检在 create_preflight.go，配置落地在
// create_config.go，启动确认在 create_start.go。

import (
	"fmt"
	"net"
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

// NetworkMode 网络地址模式。
const (
	NetModeDHCP   = `dhcp`
	NetModeStatic = `static`
	NetModeNone   = `none`
)

// NetworkOptions 容器网卡参数，对应 PVE 的 net[n] 配置项。
type NetworkOptions struct {
	// Bridge 宿主机桥接口名（PVE 的 lxc.net.0.link）。
	Bridge string `json:"bridge,omitempty"`
	// Mode dhcp / static / none；空按 dhcp 处理。
	Mode string `json:"mode,omitempty"`
	// IP 静态地址（IPv4）。
	IP string `json:"ip,omitempty"`
	// Gateway 静态网关。
	Gateway string `json:"gateway,omitempty"`
	// VLAN 802.1Q VLAN ID，0 表示不做 VLAN。
	VLAN int `json:"vlan,omitempty"`
	// MAC 自定义 MAC；空则由 LXC 生成。
	MAC string `json:"mac,omitempty"`
	// MTU 网卡 MTU，0 表示沿用桥的 MTU。
	MTU int `json:"mtu,omitempty"`
}

// CreateContainerOptions 创建 LXC 容器参数。
type CreateContainerOptions struct {
	Name string `json:"name"`
	// ImageID 远程缓存镜像（dist/release/arch/variant）或本地镜像（local/name）。
	ImageID string `json:"image_id"`
	// Start 创建完成后立即启动。
	Start bool `json:"start"`
	// Mirror 远程镜像创建时使用的镜像站；空则使用镜像缓存记录的镜像站。
	Mirror string `json:"mirror,omitempty"`

	// Hostname 容器主机名（lxc.uts.name），空则取容器名。
	Hostname string `json:"hostname,omitempty"`
	// Cores CPU 核数（按 cpuset 绑定前 N 个逻辑核），0 表示不限制。
	Cores int `json:"cores,omitempty"`
	// MemoryMB 内存上限（MiB），0 表示不限制。
	MemoryMB int `json:"memory_mb,omitempty"`
	// SwapMB swap 上限（MiB），0 表示不限制；与 MemoryMB 同时生效。
	SwapMB int `json:"swap_mb,omitempty"`
	// OnBoot 宿主机启动时自动拉起（lxc.start.auto）。
	OnBoot bool `json:"onboot,omitempty"`
	// Nameserver 容器内 /etc/resolv.conf 的 nameserver。
	Nameserver string `json:"nameserver,omitempty"`
	// SearchDomain 容器内 /etc/resolv.conf 的 search 域。
	SearchDomain string `json:"search_domain,omitempty"`
	// Network 网卡参数；nil 表示按默认桥 + DHCP 处理。
	Network *NetworkOptions `json:"network,omitempty"`
}

// 创建参数默认值（偶数取值便于后续按 2 的倍数扩容）。
const (
	defaultCores         = 2
	defaultMemoryMB      = 512
	defaultSwapMB        = 512
	fallbackContainerDNS = `223.5.5.5`
)

// defaultContainerNameserver 优先复用宿主机 resolv.conf 中的 IPv4 DNS，
// 避免面板/API 未显式传 nameserver 时容器只拿到 systemd-resolved 的空壳
// stub（Debian trixie 镜像默认如此）。宿主机只配置 127.* 等本地地址时
// 回落到公共 DNS，保证新建容器开箱可解析。
func defaultContainerNameserver() string {
	if body, err := os.ReadFile(`/etc/resolv.conf`); err == nil {
		for _, line := range strings.Split(string(body), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 || strings.Compare(fields[0], `nameserver`) != 0 {
				continue
			}
			ip := net.ParseIP(strings.TrimSpace(fields[1]))
			if ip == nil || ip.To4() == nil {
				continue
			}
			if ip4 := ip.To4(); ip4[0] == 127 {
				continue
			}
			return ip.String()
		}
	}
	return fallbackContainerDNS
}

var hostnamePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// containerNameMaxLen 容器名长度上限（与服务层容器校验一致，防误粘超长名）。
const containerNameMaxLen = 128

// containerNamePattern 容器名约束（与服务层一致）：字母数字开头，仅含字母数字 _ . -。
var containerNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

// validContainerName 容器名合法性校验，create 与桥端点 rename 共用
// （纵深防御：unix socket 桥可被本机进程直调，不能只依赖上层 handler 校验）。
func validContainerName(name string) bool {
	return strings.Compare(name, ``) != 0 && len(name) <= containerNameMaxLen && containerNamePattern.MatchString(name)
}

// normalized 返回补齐默认值后的参数副本。
func (o CreateContainerOptions) normalized() CreateContainerOptions {
	out := o
	out.Name = strings.TrimSpace(out.Name)
	out.Hostname = strings.TrimSpace(out.Hostname)
	if strings.Compare(out.Hostname, ``) == 0 {
		out.Hostname = out.Name
	}
	out.Cores = evenOr(out.Cores, defaultCores)
	out.MemoryMB = evenOr(out.MemoryMB, defaultMemoryMB)
	out.SwapMB = evenOr(out.SwapMB, defaultSwapMB)
	out.Nameserver = strings.TrimSpace(out.Nameserver)
	if strings.Compare(out.Nameserver, ``) == 0 {
		out.Nameserver = defaultContainerNameserver()
	}
	nw := NetworkOptions{}
	if o.Network != nil {
		nw = *o.Network
	}
	nw.Bridge = strings.TrimSpace(nw.Bridge)
	nw.Mode = strings.ToLower(strings.TrimSpace(nw.Mode))
	if strings.Compare(nw.Mode, ``) == 0 {
		nw.Mode = NetModeDHCP
	}
	nw.IP = strings.TrimSpace(nw.IP)
	nw.Gateway = strings.TrimSpace(nw.Gateway)
	nw.MAC = strings.TrimSpace(nw.MAC)
	out.Network = &nw
	return out
}

// evenOr 把 n 取成不小于 2 的偶数；n<=0 时返回 def。
func evenOr(n, def int) int {
	if n <= 0 {
		return def
	}
	if n%2 != 0 {
		n++
	}
	return n
}

// validate 做不依赖宿主机状态的参数校验；依赖宿主机的检查放在 preflight。
func (o CreateContainerOptions) validate() error {
	if !validContainerName(o.Name) {
		return fmt.Errorf(`容器名非法（字母数字开头，仅含字母数字 _ . -，最长 %d 字符）`, containerNameMaxLen)
	}
	if !hostnamePattern.MatchString(o.Hostname) {
		return fmt.Errorf(`主机名 %q 非法：只允许小写字母、数字与连字符，且以字母或数字开头结尾`, o.Hostname)
	}
	if o.MemoryMB > 0 && o.MemoryMB < 32 {
		return fmt.Errorf(`内存不能小于 32 MiB`)
	}
	if o.Cores > runtime.NumCPU() {
		return fmt.Errorf(`CPU 核数 %d 超过宿主机可用核数 %d`, o.Cores, runtime.NumCPU())
	}
	if nw := o.Network; nw != nil {
		if err := validateNetwork(nw); err != nil {
			return err
		}
	}
	if strings.Compare(o.Nameserver, ``) != 0 && net.ParseIP(strings.TrimSpace(o.Nameserver)) == nil {
		return fmt.Errorf(`DNS 服务器 %q 不是合法 IP`, o.Nameserver)
	}
	return nil
}

func validateNetwork(nw *NetworkOptions) error {
	switch nw.Mode {
	case NetModeNone:
		return nil
	case NetModeDHCP:
		if strings.Compare(nw.Gateway, ``) != 0 || strings.Compare(nw.IP, ``) != 0 {
			return fmt.Errorf(`DHCP 模式不能指定静态 IP 或网关`)
		}
	case NetModeStatic:
		if strings.Compare(nw.IP, ``) == 0 || strings.Compare(nw.Gateway, ``) == 0 {
			return fmt.Errorf(`静态地址模式必须同时填写 IP 与网关`)
		}
		ip, _, err := net.ParseCIDR(strings.TrimSpace(nw.IP))
		if err != nil || ip.To4() == nil {
			return fmt.Errorf(`静态 IP %q 需为 IPv4 CIDR 形式（如 192.168.1.20/24）`, nw.IP)
		}
		if g := net.ParseIP(nw.Gateway); g == nil || g.To4() == nil {
			return fmt.Errorf(`网关 %q 不是合法 IPv4 地址`, nw.Gateway)
		}
	default:
		return fmt.Errorf(`网络模式 %q 非法，可选 dhcp / static / none`, nw.Mode)
	}
	if nw.VLAN < 0 || nw.VLAN > 4095 {
		return fmt.Errorf(`VLAN ID %d 超出 0-4095`, nw.VLAN)
	}
	if nw.MTU < 0 || (nw.MTU > 0 && nw.MTU < 576) {
		return fmt.Errorf(`MTU %d 非法（须 >= 576 或留空）`, nw.MTU)
	}
	if strings.Compare(nw.MAC, ``) != 0 {
		if _, err := net.ParseMAC(nw.MAC); err != nil {
			return fmt.Errorf(`MAC 地址 %q 非法`, nw.MAC)
		}
	}
	return nil
}

// cpusetExpr 把核数转换成 cpuset 表达式（绑定前 N 个逻辑核）。
func (o CreateContainerOptions) cpusetExpr() string {
	n := o.Cores
	if n <= 0 {
		return ``
	}
	if n > runtime.NumCPU() {
		n = runtime.NumCPU()
	}
	return `0` + `-` + strconv.Itoa(n-1)
}

// memoryBytes 返回内存上限（字节），0 表示不限制。
func (o CreateContainerOptions) memoryBytes() int64 {
	if o.MemoryMB <= 0 {
		return 0
	}
	return int64(o.MemoryMB) * 1024 * 1024
}

// swapBytes 返回 swap 上限（字节），0 表示不限制。
func (o CreateContainerOptions) swapBytes() int64 {
	if o.SwapMB <= 0 {
		return 0
	}
	return int64(o.SwapMB) * 1024 * 1024
}

// cpuCount 返回宿主机可用逻辑核数（至少 1）。
func cpuCount() int {
	n := runtime.NumCPU()
	if n <= 0 {
		return 1
	}
	return n
}
