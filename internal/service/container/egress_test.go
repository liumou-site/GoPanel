package container

import (
	"net/netip"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
)

func TestEgressRuleTagStableAndDistinct(t *testing.T) {
	a := egressRuleTag(`web-1`)
	b := egressRuleTag(`web-1`)
	c := egressRuleTag(`web-2`)
	if a != b {
		t.Fatalf(`同名容器规则备注应稳定: %s != %s`, a, b)
	}
	if a == c {
		t.Fatalf(`不同容器规则备注不应相同: %s == %s`, a, c)
	}
	if len(a) <= len(egressRulePrefix) || a[:len(egressRulePrefix)] != egressRulePrefix {
		t.Fatalf(`规则备注前缀异常: %s`, a)
	}
}

func TestEgressContainerIPsDedup(t *testing.T) {
	inspect := &container.InspectResponse{
		NetworkSettings: &container.NetworkSettings{Networks: map[string]*network.EndpointSettings{
			`bridge`: {IPAddress: netip.MustParseAddr(`172.17.0.2`)},
			`app`:    {IPAddress: netip.MustParseAddr(`172.17.0.2`), GlobalIPv6Address: netip.MustParseAddr(`fd00::2`)},
		}},
	}
	ips := egressContainerIPs(inspect)
	if len(ips.v4) != 1 || ips.v4[0] != `172.17.0.2` {
		t.Fatalf(`IPv4 去重异常: %+v`, ips.v4)
	}
	if len(ips.v6) != 1 || ips.v6[0] != `fd00::2` {
		t.Fatalf(`IPv6 提取异常: %+v`, ips.v6)
	}
}

func TestExtractEgressTag(t *testing.T) {
	line := `-A DOCKER-USER -s 172.17.0.2/32 -m comment --comment "gopanel-egress:deadbeef" -j DROP`
	if got := extractEgressTag(line); got != `gopanel-egress:deadbeef` {
		t.Fatalf(`规则备注提取异常: %q`, got)
	}
	if got := extractEgressTag(`-A DOCKER-USER -j RETURN`); got != `` {
		t.Fatalf(`非本功能规则不应提取备注: %q`, got)
	}
}
