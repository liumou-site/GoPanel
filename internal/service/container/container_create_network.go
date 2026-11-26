// container_create_network.go 创建容器时的自定义网络与固定 IP 解析。
//
// 对齐 docker run 的 --network / --ip：指定自定义网络后容器即加入该网络，
// 静态地址写在 EndpointsConfig[网络].IPAMConfig.IPv4Address。静态地址要满足
// 三个前提，任一不成立 Docker 都会在创建阶段以不直观的信息报错，因此面板
// 提前拦截：网络必须存在、驱动必须支持固定 IP（仅 bridge / overlay）、
// 地址必须落在该网络的 IPAM 子网内且未被占用。
//
// IO（inspect 网络）只在本文件内的函数里发生，纯判定拆成可单测的小函数
// （hasNetworkSubnet / staticIPv4InSubnets / staticIPv4InUse）。
package container

import (
	"context"
	"fmt"
	"net/netip"
	"strings"

	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
)

// containerNetworkDriversWithStaticIP 支持固定 IP 的网络驱动（host / none / macvlan 等不支持）。
var containerNetworkDriversWithStaticIP = map[string]bool{`bridge`: true, `overlay`: true}

// resolveContainerNetwork 校验自定义网络与固定 IP，返回规范化后的网络名与静态
// 地址（未指定固定 IP 时地址为零值，网络名原样返回）。
//
// 网络与地址同时为空时不做任何检查（沿用 Docker 默认 bridge，无需 inspect）。
// 只填了网络、没填固定 IP 时同样直接放行：容器加入网络即可，地址交给 IPAM。
func (s *Service) resolveContainerNetwork(networkName, staticIP string) (string, netip.Addr, error) {
	name := strings.TrimSpace(networkName)
	ip := strings.TrimSpace(staticIP)
	if ip == `` || name == `` {
		return name, netip.Addr{}, nil
	}
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return ``, netip.Addr{}, err
	}
	defer func() { _ = cli.Close() }()
	return inspectNetworkForStaticIP(ctx, cli, name, ip)
}

// inspectNetworkForStaticIP 读取网络详情并逐项校验固定 IP 的可用性。
func inspectNetworkForStaticIP(
	ctx context.Context, cli *client.Client, networkName, staticIP string,
) (string, netip.Addr, error) {
	res, err := cli.NetworkInspect(ctx, networkName, client.NetworkInspectOptions{})
	if err != nil {
		return ``, netip.Addr{}, fmt.Errorf(`网络 %s 不存在或不可用: %v`, networkName, err)
	}
	insp := &res.Network
	if name := strings.TrimSpace(insp.Name); name != `` {
		networkName = name
	}
	addr, err := netip.ParseAddr(staticIP)
	if err != nil || !addr.Is4() {
		return ``, netip.Addr{}, fmt.Errorf(`固定 IPv4 地址不合法: %q`, staticIP)
	}
	if !containerNetworkDriversWithStaticIP[strings.ToLower(insp.Driver)] {
		return ``, netip.Addr{}, fmt.Errorf(
			`网络 %s 的驱动 %s 不支持固定 IP（仅 bridge / overlay 支持）`, networkName, insp.Driver)
	}
	if !hasNetworkSubnet(insp.IPAM.Config) {
		return ``, netip.Addr{}, fmt.Errorf(
			`网络 %s 未声明 IPAM 子网，无法固定 IP；请先为该网络指定子网（如 172.20.0.0/16）`, networkName)
	}
	if !staticIPv4InSubnets(addr, insp.IPAM.Config) {
		return ``, netip.Addr{}, fmt.Errorf(
			`固定 IP %s 不在网络 %s 的子网内，请核对网络 IPAM 配置`, addr, networkName)
	}
	if staticIPv4InUse(insp.Containers, addr) {
		return ``, netip.Addr{}, fmt.Errorf(`固定 IP %s 已被网络 %s 上的容器占用`, addr, networkName)
	}
	return networkName, addr, nil
}

// hasNetworkSubnet 网络是否声明了至少一个有效 IPAM 子网。
// 未声明子网的网络由 Docker 自动分配网段，用户无法预知可用地址，此时固定 IP
// 只能报错——报「未声明子网」比「不在子网内」更能说清该做什么。
func hasNetworkSubnet(cfgs []network.IPAMConfig) bool {
	for _, c := range cfgs {
		if c.Subnet.IsValid() {
			return true
		}
	}
	return false
}

// staticIPv4InSubnets 判断地址是否落在网络的任一 IPAM 子网内。
// 网络未声明子网（由 Docker 自动分配网段）时无法做包含判定，返回 false，
// 由调用方先给出「网络未声明子网」这一更准确的提示。
func staticIPv4InSubnets(addr netip.Addr, cfgs []network.IPAMConfig) bool {
	for _, c := range cfgs {
		if c.Subnet.IsValid() && c.Subnet.Contains(addr) {
			return true
		}
	}
	return false
}

// staticIPv4InUse 判断地址是否已被网络上的容器端点占用。
func staticIPv4InUse(containers map[string]network.EndpointResource, addr netip.Addr) bool {
	for _, ep := range containers {
		if ep.IPv4Address.IsValid() && ep.IPv4Address.Addr() == addr {
			return true
		}
	}
	return false
}
