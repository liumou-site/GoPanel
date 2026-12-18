// store_network_app_runtime.go 应用注册网络（app.toml 的 [[networks]]）的
// 安装前准备：不存在时按声明创建；已存在时校验驱动 / 网段 / 网关是否与声明
// 一致。配置不一致且没有容器引用时删除重建；仍有容器引用时直接拦截安装，
// 避免改动运行中容器的网络或带着错误网段继续启动。
package service

import (
	"fmt"
	"net/netip"
	"sort"
	"strings"
)

// storeNetworkExpect 一条应用声明网络在引擎侧应对应的配置。
type storeNetworkExpect struct {
	Name    string
	Driver  string
	Subnet  string
	Gateway string
}

// storeNetworkInspect 是 docker network inspect 返回的最小字段集合。
type storeNetworkInspect struct {
	Name       string `json:"Name"`
	Driver     string `json:"Driver"`
	Containers map[string]struct {
		Name string `json:"Name"`
	} `json:"Containers"`
	IPAM struct {
		Config []struct {
			Subnet  string `json:"Subnet"`
			Gateway string `json:"Gateway"`
		} `json:"Config"`
	} `json:"IPAM"`
}

// storeNetworkExpectOf 规范化声明里的网络名 / 驱动 / 网段 / 网关。
func storeNetworkExpectOf(n StoreNetwork) storeNetworkExpect {
	driver := strings.TrimSpace(n.Driver)
	if strings.Compare(driver, ``) == 0 {
		driver = `bridge`
	}
	return storeNetworkExpect{
		Name:    strings.TrimSpace(n.Name),
		Driver:  driver,
		Subnet:  strings.TrimSpace(n.Subnet),
		Gateway: strings.TrimSpace(n.Gateway),
	}
}

// uniqueStoreAppNetworkExpects 按网络名去重（规范化后同网络会按服务展开多条），
// 返回按名称排序的期望配置列表。
func uniqueStoreAppNetworkExpects(nets []StoreNetwork) []storeNetworkExpect {
	seen := make(map[string]struct{}, len(nets))
	out := make([]storeNetworkExpect, 0, len(nets))
	for _, n := range nets {
		want := storeNetworkExpectOf(n)
		if strings.Compare(want.Name, ``) == 0 {
			continue
		}
		if _, dup := seen[want.Name]; dup {
			continue
		}
		seen[want.Name] = struct{}{}
		out = append(out, want)
	}
	sort.Slice(out, func(i, j int) bool { return strings.Compare(out[i].Name, out[j].Name) < 0 })
	return out
}

// expectedStoreNetworkGateway 返回声明网络应使用的网关：显式声明优先，
// 未声明时按 Docker 对 --subnet 的默认规则取子网首个可用地址。
func expectedStoreNetworkGateway(want storeNetworkExpect) string {
	if strings.Compare(want.Gateway, ``) != 0 {
		return want.Gateway
	}
	prefix, hasSubnet, err := parseStoreNetworkPrefix(want.Subnet)
	if err != nil || !hasSubnet {
		return ``
	}
	next := prefix.Addr().Next()
	if !next.IsValid() {
		return ``
	}
	return next.String()
}

// storeNetworkInspectIPv4 取 inspect 结果里的 IPv4 子网 / 网关。
func storeNetworkInspectIPv4(info storeNetworkInspect) (string, string) {
	fallbackSubnet, fallbackGateway := ``, ``
	for _, cfg := range info.IPAM.Config {
		subnet := strings.TrimSpace(cfg.Subnet)
		gateway := strings.TrimSpace(cfg.Gateway)
		if fallbackSubnet == `` && fallbackGateway == `` {
			fallbackSubnet, fallbackGateway = subnet, gateway
		}
		prefix, err := netip.ParsePrefix(subnet)
		if err == nil && prefix.Addr().Is4() {
			return prefix.Masked().String(), gateway
		}
	}
	return fallbackSubnet, fallbackGateway
}

// sameStoreNetworkAddr 比较两个网关地址（解析失败时按字符串相等比较）。
func sameStoreNetworkAddr(a, b string) bool {
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	if strings.Compare(a, b) == 0 {
		return true
	}
	aa, errA := netip.ParseAddr(a)
	bb, errB := netip.ParseAddr(b)
	return errA == nil && errB == nil && aa == bb
}

// storeNetworkConfigMismatch 返回现有网络与声明不一致的原因；一致时返回空串。
func storeNetworkConfigMismatch(info storeNetworkInspect, want storeNetworkExpect) string {
	if actualDriver := strings.TrimSpace(info.Driver); actualDriver != `` &&
		!strings.EqualFold(actualDriver, want.Driver) {
		return fmt.Sprintf(`驱动不一致：现有 %s，应用声明 %s`, actualDriver, want.Driver)
	}
	actualSubnet, actualGateway := storeNetworkInspectIPv4(info)
	if strings.Compare(want.Subnet, ``) != 0 {
		prefix, _, err := parseStoreNetworkPrefix(want.Subnet)
		if err == nil && strings.Compare(actualSubnet, prefix.String()) != 0 {
			return fmt.Sprintf(`网段不一致：现有 %s，应用声明 %s`, actualSubnet, prefix.String())
		}
	}
	if expectedGateway := expectedStoreNetworkGateway(want); strings.Compare(expectedGateway, ``) != 0 {
		if !sameStoreNetworkAddr(actualGateway, expectedGateway) {
			return fmt.Sprintf(`网关不一致：现有 %s，应用声明 %s`, actualGateway, expectedGateway)
		}
	}
	return ``
}

// storeNetworkContainerNames 返回当前接入该网络的容器名 / ID 摘要。
func storeNetworkContainerNames(info storeNetworkInspect) []string {
	names := make([]string, 0, len(info.Containers))
	for id, endpoint := range info.Containers {
		name := strings.TrimPrefix(strings.TrimSpace(endpoint.Name), `/`)
		if strings.Compare(name, ``) == 0 {
			if len(id) > 12 {
				id = id[:12]
			}
			name = id
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
