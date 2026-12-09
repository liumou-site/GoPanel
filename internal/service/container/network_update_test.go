// network_update_test.go 网络更新的校验与组装单测（纯函数不触 Docker）。
package container

import (
	"net/netip"
	"sort"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/network"
)

// mapToKV 把 map 展开成键值对列表（按 Key 排序，便于对比与测试）。
func mapToKV(in map[string]string) []ContainerCreateKV {
	if len(in) == 0 {
		return nil
	}
	keys := make([]string, 0, len(in))
	for k := range in {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]ContainerCreateKV, 0, len(in))
	for _, k := range keys {
		out = append(out, ContainerCreateKV{Key: k, Value: in[k]})
	}
	return out
}

// stringPtr 取字符串指针，便于构造可选入参。
func stringPtr(v string) *string { return &v }

// baseDraft 双栈网络的现状：v4 + v6 各一段子网，带一个驱动选项与标签。
func baseDraft() networkDraft {
	return networkDraft{
		Name: `app-net`, Driver: `bridge`, IPv4: true, IPv6: true,
		IPv4Subnet: `172.30.0.0/24`, IPv4Gateway: `172.30.0.1`,
		IPv6Subnet: `fd00::/64`, IPv6Gateway: `fd00::1`,
		Options: map[string]string{`com.docker.network.bridge.name`: `br-app`},
		Labels:  map[string]string{`owner`: `gopanel`},
	}
}

func TestBuildNetworkUpdateOptionsNoChange(t *testing.T) {
	draft := baseDraft()
	same := baseDraft()
	in := &NetworkUpdateInput{
		IPv4: boolPtr(true), IPv6: boolPtr(true),
		IPv4Subnet: stringPtr(`172.30.0.0/24`), IPv6Subnet: stringPtr(`fd00::/64`),
		Options: &[]ContainerCreateKV{{Key: `com.docker.network.bridge.name`, Value: `br-app`}},
	}
	opts, changed, err := buildNetworkUpdateOptions(draft, in)
	if err != nil {
		t.Fatalf("期望通过，实际失败: %v", err)
	}
	if changed {
		t.Fatalf("入参与现状一致时不应判为有改动: %+v", opts)
	}
	if strings.Compare(same.IPv4Subnet, draft.IPv4Subnet) != 0 {
		t.Fatalf("draft 不应被修改")
	}
}

func TestBuildNetworkUpdateOptionsSubnetNormalized(t *testing.T) {
	// 省略位宽 / 带主机位 / 大小写不同的写法都算「无改动」，不白重建一次网络。
	draft := baseDraft()
	cases := []struct {
		name string
		in   *NetworkUpdateInput
	}{
		{name: `省略位宽`, in: &NetworkUpdateInput{IPv4Subnet: stringPtr(`172.30.0.0`)}},
		{name: `带主机位`, in: &NetworkUpdateInput{IPv4Subnet: stringPtr(`172.30.0.99/24`)}},
		{name: `网关同值`, in: &NetworkUpdateInput{IPv4Gateway: stringPtr(`172.30.0.1`)}},
		{name: `IPv6 省略位宽`, in: &NetworkUpdateInput{IPv6Subnet: stringPtr(`fd00::`)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, changed, err := buildNetworkUpdateOptions(draft, tc.in); err != nil {
				t.Fatalf("期望通过，实际失败: %v", err)
			} else if changed {
				t.Fatalf("归一化后等价，不应判为有改动")
			}
		})
	}
}

func TestBuildNetworkUpdateOptionsSubnetNeedsForce(t *testing.T) {
	draft := baseDraft()
	in := &NetworkUpdateInput{IPv4Subnet: stringPtr(`172.31.0.0/24`), IPv4Gateway: stringPtr(`172.31.0.1`)}
	if _, _, err := buildNetworkUpdateOptions(draft, in); err == nil {
		t.Fatalf("改子网未显式确认时应报错")
	}
	in.Force = true
	opts, changed, err := buildNetworkUpdateOptions(draft, in)
	if err != nil {
		t.Fatalf("显式确认后应通过，实际失败: %v", err)
	}
	if !changed {
		t.Fatalf("应判为有改动")
	}
	if opts.IPAM == nil || len(opts.IPAM.Config) != 2 {
		t.Fatalf("双栈应各占一条 IPAM.Config: %+v", opts.IPAM)
	}
	if got := opts.IPAM.Config[0].Subnet.String(); strings.Compare(got, `172.31.0.0/24`) != 0 {
		t.Fatalf("IPv4 子网应为 172.31.0.0/24: %q", got)
	}
	if got := opts.IPAM.Config[1].Gateway.String(); strings.Compare(got, `fd00::1`) != 0 {
		t.Fatalf("未改动的 IPv6 网关应保留: %q", got)
	}
}

func TestBuildNetworkUpdateOptionsToggleIPv6(t *testing.T) {
	draft := baseDraft()
	// 关掉 IPv6：开关生效、v6 子网作废，v4 原样保留
	opts, changed, err := buildNetworkUpdateOptions(draft, &NetworkUpdateInput{
		IPv6: boolPtr(false), IPv6Subnet: stringPtr(``), IPv6Gateway: stringPtr(``), Force: true,
	})
	if err != nil || !changed {
		t.Fatalf("关闭 IPv6 应通过并判为有改动: err=%v changed=%v", err, changed)
	}
	if opts.EnableIPv6 == nil || *opts.EnableIPv6 {
		t.Fatalf("应关闭 IPv6")
	}
	if opts.EnableIPv4 == nil || !*opts.EnableIPv4 {
		t.Fatalf("IPv4 应保持启用")
	}
	if len(opts.IPAM.Config) != 1 || strings.Compare(opts.IPAM.Config[0].Subnet.String(), `172.30.0.0/24`) != 0 {
		t.Fatalf("关闭 IPv6 后 IPAM 只应剩 IPv4: %+v", opts.IPAM)
	}
}

func TestBuildNetworkUpdateOptionsKeepBothOff(t *testing.T) {
	draft := baseDraft()
	in := &NetworkUpdateInput{IPv4: boolPtr(false), IPv6: boolPtr(false), Force: true}
	if _, _, err := buildNetworkUpdateOptions(draft, in); err == nil {
		t.Fatalf("两个协议都关掉时应报错")
	}
}

func TestBuildNetworkUpdateOptionsBadSubnet(t *testing.T) {
	draft := baseDraft()
	cases := []struct {
		name string
		in   *NetworkUpdateInput
	}{
		{name: `IPv6 填成 IPv4 段`, in: &NetworkUpdateInput{IPv6Subnet: stringPtr(`10.0.0.0/24`), Force: true}},
		{name: `网关不在子网内`, in: &NetworkUpdateInput{
			IPv4Subnet: stringPtr(`172.31.0.0/24`), IPv4Gateway: stringPtr(`10.0.0.1`), Force: true}},
		{name: `子网字面量非法`, in: &NetworkUpdateInput{IPv4Subnet: stringPtr(`not-a-cidr`), Force: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := buildNetworkUpdateOptions(draft, tc.in); err == nil {
				t.Fatalf("期望校验失败，实际通过")
			}
		})
	}
}

func TestDraftFromNetworkSplitsFamilies(t *testing.T) {
	ns := &network.Inspect{
		Network: network.Network{
			Name: `dual-net`, Driver: `bridge`, EnableIPv4: true, EnableIPv6: true,
			Options: map[string]string{`k`: `v`}, Labels: map[string]string{`l`: `1`},
			IPAM: network.IPAM{Config: []network.IPAMConfig{
				{Subnet: netip.MustParsePrefix(`172.30.0.0/24`), Gateway: netip.MustParseAddr(`172.30.0.1`)},
				{Subnet: netip.MustParsePrefix(`fd00::/64`), Gateway: netip.MustParseAddr(`fd00::1`)},
			}},
		},
	}
	d := draftFromNetwork(ns)
	if strings.Compare(d.IPv4Subnet, `172.30.0.0/24`) != 0 || strings.Compare(d.IPv4Gateway, `172.30.0.1`) != 0 {
		t.Fatalf("IPv4 段归属错误: %q / %q", d.IPv4Subnet, d.IPv4Gateway)
	}
	if strings.Compare(d.IPv6Subnet, `fd00::/64`) != 0 || strings.Compare(d.IPv6Gateway, `fd00::1`) != 0 {
		t.Fatalf("IPv6 段归属错误: %q / %q", d.IPv6Subnet, d.IPv6Gateway)
	}
	if len(mapToKV(d.Options)) != 1 || strings.Compare(mapToKV(d.Options)[0].Key, `k`) != 0 {
		t.Fatalf("驱动选项未带出: %+v", d.Options)
	}
	// 复制语义：改 draft 不该影响 inspect 结果
	d.Options[`k`] = `changed`
	if strings.Compare(ns.Options[`k`], `v`) != 0 {
		t.Fatalf("draft 的选项应为副本")
	}
}
