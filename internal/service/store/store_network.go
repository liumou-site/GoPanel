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
	Name      string   `json:"name"`       // 网络名（compose networks 键，必填）
	Driver    string   `json:"driver"`     // 驱动（bridge / overlay，缺省 bridge）
	Subnet    string   `json:"subnet"`     // IPAM 子网（CIDR，如 172.20.0.0/16）
	Gateway   string   `json:"gateway"`    // 网关地址（可空，按子网首个可用地址）
	External  bool     `json:"external"`   // 是否为外部已存在网络（true 时不创建、不改配置）
	Service   string   `json:"service"`    // 接入网络/分配固定 IP 的服务名（compose services 键，可空）
	StaticIP  string   `json:"static_ip"`  // 该服务的固定 IPv4（须落在 subnet 内，可空）
	AttachAll bool     `json:"attach_all"` // 是否把该网络接入全部服务（跳过 network_mode 服务）
	Aliases   []string `json:"aliases"`    // 该服务在此网络上的别名（容器名 DNS 互通）
	Official  bool     `json:"-"`          // 是否由面板为官方商店应用补写（见类型说明）
}

// storeNetworkGroup 同名网络的分组结果：网络级配置只保留一份，服务挂载
// 按 (网络名, 服务名) 累加；这样同一自定义网络可以为多个服务分别分配固定 IP。
type storeNetworkGroup struct {
	Name        string
	Driver      string
	Subnet      string
	Gateway     string
	External    bool
	AttachAll   bool
	Official    bool
	Attachments []StoreNetwork
	seenService map[string]struct{}
	seenIP      map[string]string
}

// normalizeStoreNetworks 规范化并校验 [[networks]] 声明：
// 丢弃名称非法的条目；按网络名分组，同名后续条目省略的网络级字段继承首个
// 条目，显式配置冲突、同一服务重复挂载、同一网络固定 IP 冲突、别名非法均报错。
// 同一网络的多条声明会被展开为「每个服务一条（网络配置一致）」的声明列表，
// 保持旧版单条声明的形态与导出兼容；attach_all 只保留在首条上。
func normalizeStoreNetworks(raw []networkRaw) ([]StoreNetwork, error) {
	groups := make(map[string]*storeNetworkGroup, len(raw))
	order := make([]string, 0, len(raw))
	for _, item := range raw {
		name := strings.TrimSpace(item.Name)
		if strings.Compare(name, ``) == 0 || !storeNetworkNamePattern.MatchString(name) {
			continue
		}
		g, ok := groups[name]
		if !ok || g == nil {
			driver := strings.TrimSpace(item.Driver)
			if strings.Compare(driver, ``) == 0 {
				driver = `bridge`
			}
			g = &storeNetworkGroup{
				Name: name, Driver: driver,
				Subnet: strings.TrimSpace(item.Subnet), Gateway: strings.TrimSpace(item.Gateway),
				External: item.External, AttachAll: item.AttachAll, Official: item.Official,
				seenService: map[string]struct{}{}, seenIP: map[string]string{},
			}
			groups[name] = g
			order = append(order, name)
		} else if err := mergeStoreNetworkConfig(g, item); err != nil {
			return nil, err
		}
		service := strings.TrimSpace(item.Service)
		staticIP := strings.TrimSpace(item.StaticIP)
		aliases := normalizeStoreNetworkAliases(item.Aliases)
		if strings.Compare(service, ``) == 0 {
			if strings.Compare(staticIP, ``) != 0 || len(aliases) != 0 {
				return nil, fmt.Errorf(`网络 %s 声明了 static_ip/aliases 但缺少 service`, name)
			}
			continue
		}
		if _, dup := g.seenService[service]; dup {
			return nil, fmt.Errorf(`网络 %s 对服务 %s 重复声明，一个服务在同一网络只能配置一次`, name, service)
		}
		if strings.Compare(staticIP, ``) != 0 {
			if owner, used := g.seenIP[staticIP]; used {
				return nil, fmt.Errorf(`网络 %s 的固定 IP %s 被服务 %s 与 %s 重复占用`, name, staticIP, owner, service)
			}
			g.seenIP[staticIP] = service
		}
		g.seenService[service] = struct{}{}
		g.Attachments = append(g.Attachments, StoreNetwork{
			Name: name, Service: service, StaticIP: staticIP, Aliases: aliases,
		})
	}
	out := make([]StoreNetwork, 0, len(raw))
	for _, name := range order {
		g := groups[name]
		if g == nil {
			continue
		}
		base := StoreNetwork{
			Name: g.Name, Driver: g.Driver, Subnet: g.Subnet, Gateway: g.Gateway,
			External: g.External, AttachAll: g.AttachAll, Official: g.Official,
		}
		if err := validateStoreNetwork(&base); err != nil {
			return nil, err
		}
		if len(g.Attachments) == 0 {
			out = append(out, base)
			continue
		}
		for i, att := range g.Attachments {
			entry := base
			entry.Service = att.Service
			entry.StaticIP = att.StaticIP
			entry.Aliases = append([]string(nil), att.Aliases...)
			if i > 0 {
				entry.AttachAll = false
			}
			if err := validateStoreNetwork(&entry); err != nil {
				return nil, err
			}
			out = append(out, entry)
		}
	}
	return out, nil
}

// mergeStoreNetworkConfig 校验同名后续条目的网络级配置与首个条目一致；
// 后续条目省略（空）的 driver/subnet/gateway 继承首个条目，显式冲突报错。
func mergeStoreNetworkConfig(g *storeNetworkGroup, item networkRaw) error {
	if d := strings.TrimSpace(item.Driver); strings.Compare(d, ``) != 0 && !strings.EqualFold(d, g.Driver) {
		return fmt.Errorf(`网络 %s 的 driver 声明冲突：%s vs %s`, g.Name, g.Driver, d)
	}
	if v := strings.TrimSpace(item.Subnet); strings.Compare(v, ``) != 0 {
		if strings.Compare(g.Subnet, ``) == 0 {
			g.Subnet = v
		} else if strings.Compare(g.Subnet, v) != 0 {
			return fmt.Errorf(`网络 %s 的 subnet 声明冲突：%s vs %s`, g.Name, g.Subnet, v)
		}
	}
	if v := strings.TrimSpace(item.Gateway); strings.Compare(v, ``) != 0 {
		if strings.Compare(g.Gateway, ``) == 0 {
			g.Gateway = v
		} else if strings.Compare(g.Gateway, v) != 0 {
			return fmt.Errorf(`网络 %s 的 gateway 声明冲突：%s vs %s`, g.Name, g.Gateway, v)
		}
	}
	if item.External && !g.External {
		return fmt.Errorf(`网络 %s 的 external 声明冲突`, g.Name)
	}
	g.AttachAll = g.AttachAll || item.AttachAll
	g.Official = g.Official || item.Official
	return nil
}

// normalizeStoreNetworkAliases 归一化别名列表：去空白、去重、保序。
func normalizeStoreNetworkAliases(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, a := range raw {
		a = strings.TrimSpace(a)
		if strings.Compare(a, ``) == 0 {
			continue
		}
		if _, dup := seen[a]; dup {
			continue
		}
		seen[a] = struct{}{}
		out = append(out, a)
	}
	if len(out) == 0 {
		return nil
	}
	return out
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
	if err := validateStoreNetworkAliases(net); err != nil {
		return err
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

// validateStoreNetworkAliases 别名只在该网络挂载到指定服务时有意义：
// 每个别名须符合容器 DNS 标签约束（复用网络名规则：字母数字开头，允许 _ . -）。
func validateStoreNetworkAliases(net *StoreNetwork) error {
	if len(net.Aliases) == 0 {
		return nil
	}
	if strings.Compare(net.Service, ``) == 0 {
		return fmt.Errorf(`网络 %s 声明了 aliases 但缺少 service（别名属于具体服务）`, net.Name)
	}
	for _, alias := range net.Aliases {
		if !storeNetworkNamePattern.MatchString(alias) {
			return fmt.Errorf(`网络 %s 的别名不合法: %q`, net.Name, alias)
		}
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
		if len(n.Aliases) > 0 {
			aliases := make([]string, 0, len(n.Aliases))
			for _, alias := range n.Aliases {
				aliases = append(aliases, RenderStoreTemplate(alias, vars))
			}
			n.Aliases = aliases
		}
		out = append(out, n)
	}
	return out
}
