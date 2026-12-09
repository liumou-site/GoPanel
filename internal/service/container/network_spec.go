// network_spec.go 创建 / 连接网络的入参校验与 Docker 参数组装（纯函数不触
// Docker，映射关系由单测覆盖）。字段语义对齐 docker network create CLI：
// 名称/驱动 → 创建选项，子网/网关 → IPAM.Config（IPv4 与 IPv6 各占一条），
// 别名/静态地址 → EndpointSettings.IPAMConfig。
package container

import (
	"fmt"
	"net/netip"
	"regexp"
	"strings"

	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
)

// networkNameMaxLen 网络名长度上限（Docker 自身约束为 255，面板收紧防误粘）
const networkNameMaxLen = 128

// networkNamePattern Docker 网络名约束：字母数字开头，仅含字母数字 _ . -
var networkNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

// networkDrivers 支持的驱动（面板放开单机与集群常用项，其余由引擎报错兜底）。
var networkDrivers = map[string]bool{
	`bridge`: true, `host`: true, `none`: true, `overlay`: true, `macvlan`: true,
}

// buildNetworkCreateOptions 校验并组装创建网络的 Docker 参数。
func buildNetworkCreateOptions(in *NetworkCreateInput) (client.NetworkCreateOptions, error) {
	if in == nil {
		return client.NetworkCreateOptions{}, fmt.Errorf(`参数不能为空`)
	}
	normalizeNetworkCreateInput(in)
	if strings.Compare(in.Name, ``) == 0 {
		return client.NetworkCreateOptions{}, fmt.Errorf(`网络名不能为空`)
	}
	if len(in.Name) > networkNameMaxLen || !networkNamePattern.MatchString(in.Name) {
		return client.NetworkCreateOptions{}, fmt.Errorf(
			`网络名不合法（字母数字开头，仅含字母数字 _ . -，最长 %d 字符）`, networkNameMaxLen)
	}
	if !networkDrivers[in.Driver] {
		return client.NetworkCreateOptions{}, fmt.Errorf(`网络驱动不支持: %s`, in.Driver)
	}
	ipam, err := buildIPAM(in)
	if err != nil {
		return client.NetworkCreateOptions{}, err
	}
	enable4, enable6 := in.ipv4Enabled(), in.ipv6Enabled()
	return client.NetworkCreateOptions{
		Driver:     in.Driver,
		EnableIPv4: &enable4,
		EnableIPv6: &enable6,
		IPAM:       ipam,
		Internal:   in.Internal,
		Options:    kvMap(in.Options),
		Labels:     kvMap(in.Labels),
	}, nil
}

// ipv4Enabled IPv4 是否启用（未传时按 Docker 默认启用）。
func (in *NetworkCreateInput) ipv4Enabled() bool {
	return in.IPv4 == nil || *in.IPv4
}

// ipv6Enabled IPv6 是否启用（未传时不启用）。
func (in *NetworkCreateInput) ipv6Enabled() bool {
	return in.IPv6 != nil && *in.IPv6
}

// normalizeNetworkCreateInput 归一化入参：去空白、驱动默认 bridge、
// 丢弃未填 Key 的选项 / 标签行、别名去空白去重。
func normalizeNetworkCreateInput(in *NetworkCreateInput) {
	in.Name = strings.TrimSpace(in.Name)
	in.Driver = strings.TrimSpace(in.Driver)
	if strings.Compare(in.Driver, ``) == 0 {
		in.Driver = `bridge`
	}
	in.Driver = strings.ToLower(in.Driver)
	in.IPv4Subnet = strings.TrimSpace(in.IPv4Subnet)
	in.IPv4Gateway = strings.TrimSpace(in.IPv4Gateway)
	in.IPv6Subnet = strings.TrimSpace(in.IPv6Subnet)
	in.IPv6Gateway = strings.TrimSpace(in.IPv6Gateway)
	in.Options = dropEmptyKV(in.Options)
	in.Labels = dropEmptyKV(in.Labels)
	// 勾选了协议却只填网关没填子网：网关无处可依，直接清掉避免误导
	if strings.Compare(in.IPv4Subnet, ``) == 0 {
		in.IPv4Gateway = ``
	}
	if strings.Compare(in.IPv6Subnet, ``) == 0 {
		in.IPv6Gateway = ``
	}
}

// buildIPAM 组装 IPAM：IPv4 / IPv6 各一条 Config（未启用或无子网时留空，
// 由 Docker 自动分配）。校验子网 / 网关的地址族必须与所属协议一致。
func buildIPAM(in *NetworkCreateInput) (*network.IPAM, error) {
	cfg := []network.IPAMConfig{}
	if in.ipv4Enabled() && strings.Compare(in.IPv4Subnet, ``) != 0 {
		sub, gw, err := parseSubnet(`IPv4`, in.IPv4Subnet, in.IPv4Gateway, false)
		if err != nil {
			return nil, err
		}
		cfg = append(cfg, network.IPAMConfig{Subnet: sub, Gateway: gw})
	}
	if in.ipv6Enabled() && strings.Compare(in.IPv6Subnet, ``) != 0 {
		sub, gw, err := parseSubnet(`IPv6`, in.IPv6Subnet, in.IPv6Gateway, true)
		if err != nil {
			return nil, err
		}
		cfg = append(cfg, network.IPAMConfig{Subnet: sub, Gateway: gw})
	}
	if len(cfg) == 0 {
		return nil, nil
	}
	return &network.IPAM{Config: cfg}, nil
}

// defaultSubnetBits 子网省略前缀长度时的默认位宽：IPv4 取 24（一段小网），
// IPv6 取 64（Docker 与各家云默认的整段）。前端也按同一口径预填。
func defaultSubnetBits(wantV6 bool) int {
	if wantV6 {
		return 64
	}
	return 24
}

// parseSubnet 解析并校验子网 CIDR 与可选网关地址。
//
// 子网允许省略 `/前缀长度`（`172.30.0.0` 等价于 `172.30.0.0/24`）——命令行与
// 面板里都有人这么填，Docker CLI 直接拒绝，这里补全比报错更省事。
//
// 补全走「先按地址解析、再按默认位宽构造」，而不是把 `/24` 拼进字符串交给
// netip.ParsePrefix：后者对 `10.0.0.0/24` 这类会做地址类型归一（netip 的
// ParseAddr 认出了点分四段就返回 4 字节地址，前缀便按 32 位算），对
// `10.20.30.40/64` 这种「族配不上默认位宽」的输入还会返回一个地址族都取不出来的
// 非法前缀，被下面那条族校验拒掉时错误信息会退化成「子网不合法」。
// 分开做则语义明确：地址先合法，位宽再按传入的协议族 `Is4()` 推导的上限校验。
func parseSubnet(label, subnet, gateway string, wantV6 bool) (netip.Prefix, netip.Addr, error) {
	prefix, err := parseSubnetPrefix(subnet, wantV6)
	if err != nil {
		return netip.Prefix{}, netip.Addr{}, fmt.Errorf(`%s 子网不合法: %s`, label, subnet)
	}
	if prefix.Addr().Is6() != wantV6 {
		return netip.Prefix{}, netip.Addr{}, fmt.Errorf(`%s 子网地址族不匹配: %s`, label, subnet)
	}
	if strings.Compare(gateway, ``) == 0 {
		return prefix.Masked(), netip.Addr{}, nil
	}
	addr, err := netip.ParseAddr(gateway)
	if err != nil {
		return netip.Prefix{}, netip.Addr{}, fmt.Errorf(`%s 网关不合法: %s`, label, gateway)
	}
	if addr.Is6() != wantV6 {
		return netip.Prefix{}, netip.Addr{}, fmt.Errorf(`%s 网关地址族不匹配: %s`, label, gateway)
	}
	if !prefix.Contains(addr) {
		return netip.Prefix{}, netip.Addr{}, fmt.Errorf(`%s 网关不在子网内: %s`, label, gateway)
	}
	return prefix.Masked(), addr, nil
}

// parseSubnetPrefix 解析子网：带 `/` 的按标准 CIDR 解析，省略位宽的按传入协议族
// 补默认位宽后再解析。两种写法都会先确认地址字面量合法、位宽在族内。
func parseSubnetPrefix(subnet string, wantV6 bool) (netip.Prefix, error) {
	if strings.Contains(subnet, `/`) {
		return netip.ParsePrefix(subnet)
	}
	addr, err := netip.ParseAddr(subnet)
	if err != nil {
		return netip.Prefix{}, err
	}
	bits := defaultSubnetBits(wantV6)
	if limit := addr.BitLen(); bits > limit {
		return netip.Prefix{}, fmt.Errorf(`地址族最多 %d 位，无法补默认 %d 位`, limit, bits)
	}
	return netip.PrefixFrom(addr, bits), nil
}

// buildEndpointSettings 组装连接容器的端点配置（静态地址与别名；全空时
// 返回 nil，由 Docker 自动分配地址）。
func buildEndpointSettings(in *NetworkConnectInput) (*network.EndpointSettings, error) {
	aliases := nonEmptyStrings(in.Aliases)
	var ipam *network.EndpointIPAMConfig
	if strings.Compare(in.IPv4Address, ``) != 0 || strings.Compare(in.IPv6Address, ``) != 0 {
		ipam = &network.EndpointIPAMConfig{}
		if strings.Compare(in.IPv4Address, ``) != 0 {
			addr, err := netip.ParseAddr(strings.TrimSpace(in.IPv4Address))
			if err != nil || addr.Is6() {
				return nil, fmt.Errorf(`IPv4 地址不合法: %s`, in.IPv4Address)
			}
			ipam.IPv4Address = addr
		}
		if strings.Compare(in.IPv6Address, ``) != 0 {
			addr, err := netip.ParseAddr(strings.TrimSpace(in.IPv6Address))
			if err != nil || !addr.Is6() {
				return nil, fmt.Errorf(`IPv6 地址不合法: %s`, in.IPv6Address)
			}
			ipam.IPv6Address = addr
		}
	}
	if ipam == nil && len(aliases) == 0 {
		return nil, nil
	}
	return &network.EndpointSettings{IPAMConfig: ipam, Aliases: aliases}, nil
}

// kvMap 把键值对列表转成 map（Key 已在归一化时去空白）。
func kvMap(list []ContainerCreateKV) map[string]string {
	if len(list) == 0 {
		return nil
	}
	out := make(map[string]string, len(list))
	for _, kv := range list {
		out[kv.Key] = kv.Value
	}
	return out
}
