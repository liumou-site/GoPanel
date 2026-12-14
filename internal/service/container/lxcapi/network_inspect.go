package lxcapi

// network_inspect.go LXC 宿主机网络的只读探测。
//
// 云平台上的典型故障是：容器能由 dnsmasq 拿到 IP、能 ping 通桥地址，但
// iptables-nft 的 FORWARD（policy DROP）先于 lxc-net 自建的 nft 链执行，
// 导致放行与 MASQUERADE 规则从未命中。这里把「桥 / IP / DHCP / 转发 / NAT」
// 五项拆开探测，面板才能一眼看出是哪一层断了。

import (
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// 默认网络参数，与 Debian lxc-net 的出厂值保持一致。
const (
	DefaultLXCBridge     = `lxcbr0`
	defaultLXCAddress    = `10.0.3.1/24`
	defaultLXCDHCPStart  = `10.0.3.2`
	defaultLXCDHCPEnd    = `10.0.3.254`
	defaultLXCLeaseDir   = `/var/lib/misc`
	defaultLXCLxcConfDir = `/etc/lxc`
)

// NetworkCreateOptions 创建 / 修复 LXC 宿主机网络的参数。
type NetworkCreateOptions struct {
	Bridge     string `json:"bridge,omitempty"`
	Gateway    string `json:"gateway,omitempty"`    // 桥地址，IPv4 CIDR
	DHCPStart  string `json:"dhcp_start,omitempty"` // DHCP 起始地址
	DHCPEnd    string `json:"dhcp_end,omitempty"`   // DHCP 结束地址
	Uplink     string `json:"uplink,omitempty"`     // 出站网卡，仅用于展示
	Nameserver string `json:"nameserver,omitempty"` // DHCP 下发的 DNS，逗号分隔
}

// NetworkStatus 宿主机网络 readiness 检查结果。
type NetworkStatus struct {
	Bridge    string   `json:"bridge"`
	Exists    bool     `json:"exists"`
	State     string   `json:"state"`
	IPv4      []string `json:"ipv4"`
	IPForward bool     `json:"ip_forward"`
	DHCP      bool     `json:"dhcp"`
	Forward   bool     `json:"forward"`
	NAT       bool     `json:"nat"`
	Ready     bool     `json:"ready"`
	Issues    []string `json:"issues,omitempty"`
	Actions   []string `json:"actions,omitempty"`
}

// runHostCommand 是本包执行宿主网络命令的统一入口，测试可替换。
var runHostCommand = func(name string, args ...string) (string, error) {
	// #nosec G204 -- name 由本包固定，args 均经校验或来自白名单参数。
	out, err := exec.Command(name, args...).CombinedOutput()
	return string(out), err
}

// normalized 补齐默认网络参数。
func (o NetworkCreateOptions) normalized() NetworkCreateOptions {
	out := o
	out.Bridge = strings.TrimSpace(out.Bridge)
	if strings.Compare(out.Bridge, ``) == 0 {
		out.Bridge = DefaultLXCBridge
	}
	out.Gateway = strings.TrimSpace(out.Gateway)
	if strings.Compare(out.Gateway, ``) == 0 {
		out.Gateway = defaultLXCAddress
	}
	out.DHCPStart = strings.TrimSpace(out.DHCPStart)
	if strings.Compare(out.DHCPStart, ``) == 0 {
		out.DHCPStart = defaultLXCDHCPStart
	}
	out.DHCPEnd = strings.TrimSpace(out.DHCPEnd)
	if strings.Compare(out.DHCPEnd, ``) == 0 {
		out.DHCPEnd = defaultLXCDHCPEnd
	}
	out.Uplink = strings.TrimSpace(out.Uplink)
	out.Nameserver = strings.TrimSpace(out.Nameserver)
	if strings.Compare(out.Nameserver, ``) == 0 {
		out.Nameserver = defaultContainerNameserver()
	}
	return out
}

// gatewayIP 返回桥的 IPv4 地址（去掉 CIDR 后缀）。
func (o NetworkCreateOptions) gatewayIP() string {
	cidr := o.normalized().Gateway
	parts := strings.SplitN(cidr, `/`, 2)
	return parts[0]
}

// networkCIDR 返回桥所在网段（如 10.0.3.0/24），用于 MASQUERADE 源地址匹配。
func (o NetworkCreateOptions) networkCIDR() string {
	cidr, err := parseIPv4CIDR(o.normalized().Gateway)
	if err != nil {
		return o.gatewayIP() + `/24`
	}
	return cidr
}

// InspectLXCNetwork 检查桥、IP、DHCP、转发与 NAT 是否齐备。
func InspectLXCNetwork(opt NetworkCreateOptions) NetworkStatus {
	o := opt.normalized()
	st := NetworkStatus{Bridge: o.Bridge, IPv4: []string{}, Issues: []string{}, Actions: []string{}}
	st.Exists = bridgeExists(o.Bridge)
	if !st.Exists {
		st.Issues = append(st.Issues, `宿主机不存在桥接口 `+o.Bridge)
		st.Actions = append(st.Actions, `创建桥并配置地址与 DHCP`)
		return st
	}
	st.State = bridgeAdminState(o.Bridge)
	st.IPv4 = bridgeIPv4Map()[o.Bridge]
	if strings.Compare(st.State, `up`) != 0 {
		st.Issues = append(st.Issues, `桥接口 `+o.Bridge+` 未启用`)
		st.Actions = append(st.Actions, `启用桥接口`)
	}
	if len(st.IPv4) == 0 {
		st.Issues = append(st.Issues, `桥接口 `+o.Bridge+` 未配置 IPv4`)
		st.Actions = append(st.Actions, `为桥配置 `+o.Gateway)
	}
	st.IPForward = ipForwardEnabled()
	if !st.IPForward {
		st.Issues = append(st.Issues, `宿主机未开启 IPv4 转发`)
		st.Actions = append(st.Actions, `开启 net.ipv4.ip_forward`)
	}
	st.DHCP = dhcpRunning(o.Bridge)
	if !st.DHCP {
		st.Issues = append(st.Issues, `桥上未检测到 DHCP 服务`)
		st.Actions = append(st.Actions, `启动 dnsmasq DHCP`)
	}
	network := o.networkCIDR()
	st.Forward = hostRulePresent(`-C`, `FORWARD`, `-i`, o.Bridge, `-j`, `ACCEPT`) &&
		hostRulePresent(`-C`, `FORWARD`, `-o`, o.Bridge, `-j`, `ACCEPT`)
	if !st.Forward {
		st.Issues = append(st.Issues, `FORWARD 链缺少 `+o.Bridge+` 放行规则（云平台容器无法联网的常见原因）`)
		st.Actions = append(st.Actions, `补充 FORWARD 放行规则`)
	}
	st.NAT = hostRulePresent(`-t`, `nat`, `-C`, `POSTROUTING`, `-s`, network, `-j`, `MASQUERADE`)
	if !st.NAT {
		st.Issues = append(st.Issues, `POSTROUTING 链缺少 `+network+` 的 MASQUERADE 规则`)
		st.Actions = append(st.Actions, `补充 MASQUERADE 规则`)
	}
	st.Ready = len(st.Issues) == 0
	return st
}

// validNetworkBridge 桥名只允许 Linux 网卡合法字符，避免拼接出逃逸路径。
var validNetworkBridgePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,14}$`)

func validNetworkBridge(name string) bool {
	return validNetworkBridgePattern.MatchString(name)
}

// bridgeAdminState 读取网卡管理态（IFF_UP），而不是 operstate。
// 新建且尚未接入容器的 Linux 桥处于 NO-CARRIER，operstate 会显示 down，
// 但管理态已 up、地址与 DHCP 均已就绪；按 operstate 判断会误报“未启用”。
func bridgeAdminState(name string) string {
	raw := readSysText(filepath.Join(`/sys/class/net`, name, `flags`))
	if up, ok := adminFlagsUp(raw); ok {
		if up {
			return `up`
		}
		return `down`
	}
	return readSysText(filepath.Join(`/sys/class/net`, name, `operstate`))
}

// adminFlagsUp 解析 sysfs flags，bit0 为 IFF_UP。
func adminFlagsUp(raw string) (bool, bool) {
	flags, err := strconv.ParseUint(strings.TrimSpace(raw), 0, 64)
	if err != nil {
		return false, false
	}
	return flags&0x1 != 0, true
}

// ipForwardEnabled 读取宿主机 IPv4 转发开关。
func ipForwardEnabled() bool {
	b, err := os.ReadFile(`/proc/sys/net/ipv4/ip_forward`)
	if err != nil {
		return false
	}
	return strings.Compare(strings.TrimSpace(string(b)), `1`) == 0
}

// dhcpRunning 判断桥上是否已有 DHCP 服务（租约文件或 UDP/67 监听）。
func dhcpRunning(bridge string) bool {
	lease := filepath.Join(defaultLXCLeaseDir, `dnsmasq.`+bridge+`.leases`)
	if _, err := os.Stat(lease); err == nil {
		return true
	}
	out, err := runHostCommand(`ss`, `-lun`)
	if err != nil {
		return false
	}
	return strings.Contains(out, `%`+bridge+`:67`)
}

// hostRulePresent 用 iptables -C 幂等判断规则是否存在。
func hostRulePresent(args ...string) bool {
	_, err := runHostCommand(`iptables`, args...)
	return err == nil
}

// parseIPv4CIDR 返回规范化的 IPv4 网段字符串。
var errInvalidCIDR = errors.New(`网关必须是 IPv4 CIDR`)

func parseIPv4CIDR(s string) (string, error) {
	ip, network, err := net.ParseCIDR(strings.TrimSpace(s))
	if err != nil || ip == nil || ip.To4() == nil || network == nil {
		return ``, errInvalidCIDR
	}
	return network.String(), nil
}
