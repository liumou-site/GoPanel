package container

import (
	"net/netip"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
)

func TestEgressRuleTagStableAndDistinct(t *testing.T) {
	a := egressRuleTag(`docker`, `web-1`)
	b := egressRuleTag(`docker`, `web-1`)
	c := egressRuleTag(`docker`, `web-2`)
	k := egressRuleTag(`kiri`, `web-1`)
	if a != b {
		t.Fatalf(`同引擎同名容器规则备注应稳定: %s != %s`, a, b)
	}
	if a == c {
		t.Fatalf(`同一引擎不同容器规则备注不应相同: %s == %s`, a, c)
	}
	if a == k {
		t.Fatalf(`同名容器跨引擎规则备注不应相同: %s == %s`, a, k)
	}
	if legacy := legacyEgressRuleTag(`web-1`); legacy != a {
		t.Fatalf(`Docker 新备注应与旧版兼容以便清理: %s != %s`, legacy, a)
	}
	if len(a) <= len(egressRulePrefix) || a[:len(egressRulePrefix)] != egressRulePrefix {
		t.Fatalf(`规则备注前缀异常: %s`, a)
	}
}

func TestEgressEngineNormalize(t *testing.T) {
	cases := map[string]string{
		`  `:      ``,
		`DOCKER`:  `docker`,
		` Kiri `:  `kiri`,
		`Podman`:  `podman`,
		`nerdctl`: `nerdctl`,
		`LXC`:     `lxc`,
	}
	for in, want := range cases {
		if got := normalizeEgressEngine(in); got != want {
			t.Fatalf(`normalizeEgressEngine(%q) = %q，期望 %q`, in, got, want)
		}
	}
	if got := defaultEgressEngine(``); got != `docker` {
		t.Fatalf(`空引擎默认应为 Docker: %q`, got)
	}
	if got := egressEngineLabel(`KIRI`); got != `Kiri` {
		t.Fatalf(`引擎展示名异常: %q`, got)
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
