// store_network.go 应用自定义网络声明（app.toml 的 [[networks]] 段）。
//
// 应用容器需要落在确定网段、并可能被分配固定地址时（如内网 IPAM、防火墙按
// 网段放行、多容器固定互访地址），应用在描述文件里声明网络，面板安装时把
// 声明注入编排文件顶层 networks:，并把指定服务的固定 IP 写入
// networks.<名>.ipv4_address。声明只负责编排落地，运行时的网络创建交给
// docker compose（缺省 driver=bridge，subnet 不存在时由引擎按声明创建）。
package service

import (
	"fmt"
	"net/netip"
	"regexp"
	"strings"
)

// storeNetworkNamePattern 网络名约束：字母数字开头，仅含字母数字 _ . -
var storeNetworkNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

// StoreNetwork 应用声明的自定义网络。
// Official 标记用于区分「官方商店应用由面板补写的声明」与「应用作者手写的
// 声明」：前者在面板升级规范时会被替换为新模板，后者原样保留。它不参与
// JSON 输出——前端只看到一份合并后的网络声明。
type StoreNetwork struct {
	Name     string `json:"name"`      // 网络名（compose networks 键，必填）
	Driver   string `json:"driver"`    // 驱动（bridge / overlay，缺省 bridge）
	Subnet   string `json:"subnet"`    // IPAM 子网（CIDR，如 172.20.0.0/16）
	Gateway  string `json:"gateway"`   // 网关地址（可空，按子网首个可用地址）
	External bool   `json:"external"`  // 是否为外部已存在网络（true 时不创建、不改配置）
	Service  string `json:"service"`   // 分配固定 IP 的服务名（compose services 键，可空）
	StaticIP string `json:"static_ip"` // 该服务的固定 IPv4（须落在 subnet 内，可空）
	Official bool   `json:"-"`         // 是否由面板为官方商店应用补写（见类型说明）
}

// normalizeStoreNetworks 规范化并校验 [[networks]] 声明：
// 丢弃名称非法的条目，校验驱动、子网、网关与固定 IP 的合法性。
// 声明了固定 IP 却缺服务名 / 子网，或声明了子网却缺固定 IP 时的组合，
// 一律在解析阶段报错——这类错误在安装时才暴露，代价是半个装起来的应用。
func normalizeStoreNetworks(raw []networkRaw) ([]StoreNetwork, error) {
	out := make([]StoreNetwork, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, item := range raw {
		name := strings.TrimSpace(item.Name)
		if strings.Compare(name, ``) == 0 || !storeNetworkNamePattern.MatchString(name) {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		driver := strings.TrimSpace(item.Driver)
		if strings.Compare(driver, ``) == 0 {
			driver = `bridge`
		}
		net := StoreNetwork{
			Name:     name,
			Driver:   driver,
			Subnet:   strings.TrimSpace(item.Subnet),
			Gateway:  strings.TrimSpace(item.Gateway),
			External: item.External,
			Service:  strings.TrimSpace(item.Service),
			StaticIP: strings.TrimSpace(item.StaticIP),
			Official: item.Official,
		}
		if err := validateStoreNetwork(&net); err != nil {
			return nil, err
		}
		out = append(out, net)
	}
	return out, nil
}

// validateStoreNetwork 单条网络声明的字段校验。
func validateStoreNetwork(net *StoreNetwork) error {
	subnet, hasSubnet, err := parseStoreNetworkPrefix(net.Subnet)
	if err != nil {
		return fmt.Errorf(`网络 %s 的 subnet 不合法: %w`, net.Name, err)
	}
	if strings.Compare(net.Gateway, ``) != 0 {
		gw, err := netip.ParseAddr(net.Gateway)
		if err != nil || !gw.Is4() {
			return fmt.Errorf(`网络 %s 的 gateway 不是合法 IPv4: %q`, net.Name, net.Gateway)
		}
		if hasSubnet && !subnet.Contains(gw) {
			return fmt.Errorf(`网络 %s 的 gateway %s 不在子网 %s 内`, net.Name, gw, subnet)
		}
	}
	if strings.Compare(net.StaticIP, ``) == 0 {
		return nil
	}
	if strings.Compare(net.Service, ``) == 0 {
		return fmt.Errorf(`网络 %s 声明了 static_ip 但缺少 service（固定 IP 要落在哪个服务上）`, net.Name)
	}
	addr, err := netip.ParseAddr(net.StaticIP)
	if err != nil || !addr.Is4() {
		return fmt.Errorf(`网络 %s 的 static_ip 不是合法 IPv4: %q`, net.Name, net.StaticIP)
	}
	if !hasSubnet {
		return fmt.Errorf(`网络 %s 声明了固定 IP 但缺少 subnet，无法校验地址归属`, net.Name)
	}
	if !subnet.Contains(addr) {
		return fmt.Errorf(`网络 %s 的 static_ip %s 不在子网 %s 内`, net.Name, addr, subnet)
	}
	return nil
}

// parseStoreNetworkPrefix 解析子网 CIDR；空串返回 hasSubnet=false。
func parseStoreNetworkPrefix(subnet string) (netip.Prefix, bool, error) {
	if strings.Compare(subnet, ``) == 0 {
		return netip.Prefix{}, false, nil
	}
	prefix, err := netip.ParsePrefix(subnet)
	if err != nil {
		return netip.Prefix{}, false, err
	}
	if !prefix.Addr().Is4() {
		return netip.Prefix{}, false, fmt.Errorf(`仅支持 IPv4 子网`)
	}
	return prefix.Masked(), true, nil
}

// renderStoreNetworks 对网络声明中的可模板字段应用 ${VAR} 渲染（子网 / 网关 /
// 固定 IP 一般不引用安装参数，但网络名与服务名可能按变量区分）。
func renderStoreNetworks(nets []StoreNetwork, vars map[string]string) []StoreNetwork {
	out := make([]StoreNetwork, 0, len(nets))
	for _, n := range nets {
		// 官方默认网络由面板在安装前统一创建，编排里始终按 external 引用，
		// 避免第一个安装的项目「拥有」这条网络、卸载时把其它应用一起断网。
		// 声明里显式写了 external=false 也按 external 归一化，避免同一条网络被项目托管。
		if n.Official {
			n.External = true
		}
		n.Name = RenderStoreTemplate(n.Name, vars)
		n.Driver = RenderStoreTemplate(n.Driver, vars)
		n.Subnet = RenderStoreTemplate(n.Subnet, vars)
		n.Gateway = RenderStoreTemplate(n.Gateway, vars)
		n.Service = RenderStoreTemplate(n.Service, vars)
		n.StaticIP = RenderStoreTemplate(n.StaticIP, vars)
		out = append(out, n)
	}
	return out
}
