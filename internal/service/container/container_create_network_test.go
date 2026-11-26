// container_create_network_test.go 自定义网络与固定 IP 的纯判定逻辑单测
// （不触 Docker：子网包含判定、占用判定、驱动白名单）。
package container

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/network"
)

// TestStaticIPv4InSubnets 子网包含判定：命中 / 未命中 / 无子网三种情形。
func TestStaticIPv4InSubnets(t *testing.T) {
	subnets := []network.IPAMConfig{
		{Subnet: netip.MustParsePrefix(`172.20.0.0/16`)},
		{Subnet: netip.MustParsePrefix(`10.10.0.0/24`)},
	}
	cases := []struct {
		name string
		ip   string
		want bool
	}{
		{name: `首个子网内`, ip: `172.20.5.9`, want: true},
		{name: `子网网络地址`, ip: `172.20.0.0`, want: true},
		{name: `子网广播地址`, ip: `172.20.255.255`, want: true},
		{name: `第二个子网内`, ip: `10.10.0.8`, want: true},
		{name: `不在任何子网`, ip: `192.168.1.5`, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := staticIPv4InSubnets(netip.MustParseAddr(tc.ip), subnets)
			if got != tc.want {
				t.Fatalf("staticIPv4InSubnets(%s) = %v, 期望 %v", tc.ip, got, tc.want)
			}
		})
	}
	// 网络未声明子网（Docker 自动分配网段）：无法判定，返回 false
	if staticIPv4InSubnets(netip.MustParseAddr(`172.20.0.1`), nil) {
		t.Fatalf("无子网配置时应返回 false")
	}
	// 无效子网前缀跳过，不影响有效子网判定
	mixed := []network.IPAMConfig{{}, {Subnet: netip.MustParsePrefix(`172.20.0.0/16`)}}
	if !staticIPv4InSubnets(netip.MustParseAddr(`172.20.0.1`), mixed) {
		t.Fatalf("应跳过无效子网并命中有效子网")
	}
}

// TestStaticIPv4InUse 占用判定：已分配地址命中，未分配 / 无效地址不命中。
func TestStaticIPv4InUse(t *testing.T) {
	containers := map[string]network.EndpointResource{
		`cid1`: {Name: `web`, IPv4Address: netip.MustParsePrefix(`172.20.0.2/16`)},
		`cid2`: {Name: `db`, IPv4Address: netip.MustParsePrefix(`172.20.0.3/16`)},
		// 未分配地址的端点（无 IPAM 配置）不应被误判为占用
		`cid3`: {Name: `worker`},
	}
	if !staticIPv4InUse(containers, netip.MustParseAddr(`172.20.0.2`)) {
		t.Fatalf("已分配地址应判为占用")
	}
	if staticIPv4InUse(containers, netip.MustParseAddr(`172.20.0.9`)) {
		t.Fatalf("未分配地址不应判为占用")
	}
	if staticIPv4InUse(nil, netip.MustParseAddr(`172.20.0.2`)) {
		t.Fatalf("空网络容器表不应判为占用")
	}
}

// TestContainerNetworkDriversWithStaticIP 驱动白名单：仅 bridge / overlay 支持固定 IP。
func TestContainerNetworkDriversWithStaticIP(t *testing.T) {
	for _, drv := range []string{`bridge`, `overlay`, `BRIDGE`, `Overlay`} {
		if !containerNetworkDriversWithStaticIP[strings.ToLower(drv)] {
			t.Fatalf("驱动 %s 应支持固定 IP", drv)
		}
	}
	for _, drv := range []string{`host`, `none`, `macvlan`, `ipvlan`} {
		if containerNetworkDriversWithStaticIP[strings.ToLower(drv)] {
			t.Fatalf("驱动 %s 不应支持固定 IP", drv)
		}
	}
}

// TestHasNetworkSubnet 子网声明判定：有效子网命中，空配置 / 无效前缀不命中。
func TestHasNetworkSubnet(t *testing.T) {
	if hasNetworkSubnet(nil) {
		t.Fatalf("空配置不应判定为声明了子网")
	}
	if hasNetworkSubnet([]network.IPAMConfig{{}}) {
		t.Fatalf("无效前缀不应判定为声明了子网")
	}
	if !hasNetworkSubnet([]network.IPAMConfig{{}, {Subnet: netip.MustParsePrefix(`172.20.0.0/16`)}}) {
		t.Fatalf("有效子网应判定为已声明")
	}
}
