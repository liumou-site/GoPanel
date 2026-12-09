// network_spec_test.go 创建 / 连接网络的入参校验与 Docker 参数组装单测
// （纯函数不触 Docker）。
package container

import (
	"strings"
	"testing"
)

// boolPtr 返回布尔指针，便于构造可选开关入参。
func boolPtr(v bool) *bool { return &v }

func TestBuildNetworkCreateOptions(t *testing.T) {
	cases := []struct {
		name   string
		in     *NetworkCreateInput
		wantOK bool
	}{
		{name: `最小入参：驱动默认 bridge`, in: &NetworkCreateInput{Name: `app-net`}, wantOK: true},
		{name: `空名称`, in: &NetworkCreateInput{Name: `  `}},
		{name: `非法名称字符`, in: &NetworkCreateInput{Name: `app net`}},
		{name: `符号开头名称`, in: &NetworkCreateInput{Name: `-net`}},
		{name: `不支持的驱动`, in: &NetworkCreateInput{Name: `app-net`, Driver: `weird`}},
		{name: `驱动大小写归一`, in: &NetworkCreateInput{Name: `app-net`, Driver: `BRIDGE`}, wantOK: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts, err := buildNetworkCreateOptions(tc.in)
			if tc.wantOK && err != nil {
				t.Fatalf("期望通过，实际失败: %v", err)
			}
			if !tc.wantOK {
				if err == nil {
					t.Fatalf("期望校验失败，实际通过")
				}
				return
			}
			if strings.Compare(opts.Driver, `bridge`) != 0 {
				t.Fatalf("驱动应为 bridge: %q", opts.Driver)
			}
			if opts.EnableIPv4 == nil || !*opts.EnableIPv4 {
				t.Fatalf("默认应启用 IPv4")
			}
			if opts.EnableIPv6 == nil || *opts.EnableIPv6 {
				t.Fatalf("默认不应启用 IPv6")
			}
		})
	}
}

func TestBuildNetworkCreateOptionsDualStack(t *testing.T) {
	in := &NetworkCreateInput{
		Name:        `dual-net`,
		Driver:      `bridge`,
		Internal:    true,
		IPv4:        boolPtr(true),
		IPv4Subnet:  `172.30.0.0/16`,
		IPv4Gateway: `172.30.0.1`,
		IPv6:        boolPtr(true),
		IPv6Subnet:  `fd00:abcd::/64`,
		IPv6Gateway: `fd00:abcd::1`,
		Options:     []ContainerCreateKV{{Key: `com.docker.network.bridge.name`, Value: `br-dual`}},
		Labels:      []ContainerCreateKV{{Key: `env`, Value: `prod`}},
	}
	opts, err := buildNetworkCreateOptions(in)
	if err != nil {
		t.Fatalf("双栈创建应通过: %v", err)
	}
	if opts.EnableIPv4 == nil || !*opts.EnableIPv4 || opts.EnableIPv6 == nil || !*opts.EnableIPv6 {
		t.Fatalf("双栈开关错误")
	}
	if !opts.Internal {
		t.Fatalf("internal 未透传")
	}
	if opts.IPAM == nil || len(opts.IPAM.Config) != 2 {
		t.Fatalf("IPAM 应含两条子网配置: %+v", opts.IPAM)
	}
	if got := opts.IPAM.Config[0].Subnet.String(); strings.Compare(got, `172.30.0.0/16`) != 0 {
		t.Fatalf("IPv4 子网错误: %s", got)
	}
	if got := opts.IPAM.Config[0].Gateway.String(); strings.Compare(got, `172.30.0.1`) != 0 {
		t.Fatalf("IPv4 网关错误: %s", got)
	}
	if got := opts.IPAM.Config[1].Subnet.String(); strings.Compare(got, `fd00:abcd::/64`) != 0 {
		t.Fatalf("IPv6 子网错误: %s", got)
	}
	if got := opts.IPAM.Config[1].Gateway.String(); strings.Compare(got, `fd00:abcd::1`) != 0 {
		t.Fatalf("IPv6 网关错误: %s", got)
	}
	if strings.Compare(opts.Options[`com.docker.network.bridge.name`], `br-dual`) != 0 {
		t.Fatalf("驱动选项未透传: %+v", opts.Options)
	}
	if strings.Compare(opts.Labels[`env`], `prod`) != 0 {
		t.Fatalf("标签未透传: %+v", opts.Labels)
	}
}

func TestBuildNetworkCreateOptionsIPv6Validation(t *testing.T) {
	cases := []struct {
		name string
		in   *NetworkCreateInput
	}{
		{name: `IPv6 子网填成 IPv4`, in: &NetworkCreateInput{Name: `n`, IPv6: boolPtr(true), IPv6Subnet: `10.0.0.0/8`}},
		{name: `IPv6 网关族不符`, in: &NetworkCreateInput{Name: `n`, IPv6: boolPtr(true), IPv6Subnet: `fd00::/64`, IPv6Gateway: `10.0.0.1`}},
		{name: `IPv6 网关不在子网内`, in: &NetworkCreateInput{Name: `n`, IPv6: boolPtr(true), IPv6Subnet: `fd00::/64`, IPv6Gateway: `fd01::1`}},
		{name: `IPv4 子网不是地址`, in: &NetworkCreateInput{Name: `n`, IPv4: boolPtr(true), IPv4Subnet: `172.30.0`}},
		{name: `IPv4 子网段值越界`, in: &NetworkCreateInput{Name: `n`, IPv4: boolPtr(true), IPv4Subnet: `300.1.1.1`}},
		{name: `IPv4 子网位宽越界`, in: &NetworkCreateInput{Name: `n`, IPv4: boolPtr(true), IPv4Subnet: `172.30.0.0/33`}},
		{name: `IPv4 网关族不符`, in: &NetworkCreateInput{Name: `n`, IPv4: boolPtr(true), IPv4Subnet: `172.30.0.0/16`, IPv4Gateway: `fd00::1`}},
		{name: `IPv4 网关不在子网内`, in: &NetworkCreateInput{Name: `n`, IPv4: boolPtr(true), IPv4Subnet: `172.30.0.0/16`, IPv4Gateway: `172.31.0.1`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := buildNetworkCreateOptions(tc.in); err == nil {
				t.Fatalf("期望校验失败，实际通过")
			}
		})
	}
}

func TestBuildNetworkCreateOptionsSubnetMasked(t *testing.T) {
	// 传入主机地址形式的子网时，落库前应掩成网络地址
	in := &NetworkCreateInput{Name: `n`, IPv4: boolPtr(true), IPv4Subnet: `172.30.5.9/16`}
	opts, err := buildNetworkCreateOptions(in)
	if err != nil {
		t.Fatalf("应通过: %v", err)
	}
	if got := opts.IPAM.Config[0].Subnet.String(); strings.Compare(got, `172.30.0.0/16`) != 0 {
		t.Fatalf("子网未掩码: %s", got)
	}
}

func TestBuildNetworkCreateOptionsSubnetDefaultBits(t *testing.T) {
	// 省略前缀长度时按 IPv4 /24、IPv6 /64 补全（前端预填与此同口径）
	in := &NetworkCreateInput{
		Name:       `bare-net`,
		IPv4:       boolPtr(true),
		IPv4Subnet: `172.30.0.0`,
		IPv6:       boolPtr(true),
		IPv6Subnet: `fd00:abcd::`,
	}
	opts, err := buildNetworkCreateOptions(in)
	if err != nil {
		t.Fatalf("省略位宽应通过: %v", err)
	}
	if opts.IPAM == nil || len(opts.IPAM.Config) != 2 {
		t.Fatalf("IPAM 应含两条子网配置: %+v", opts.IPAM)
	}
	if got := opts.IPAM.Config[0].Subnet.String(); strings.Compare(got, `172.30.0.0/24`) != 0 {
		t.Fatalf("IPv4 未补 /24: %s", got)
	}
	if got := opts.IPAM.Config[1].Subnet.String(); strings.Compare(got, `fd00:abcd::/64`) != 0 {
		t.Fatalf("IPv6 未补 /64: %s", got)
	}
}

func TestBuildNetworkCreateOptionsSubnetDefaultBitsFamilyMismatch(t *testing.T) {
	// 省略位宽时按传入的协议族补全，IPv6 栏填 IPv4 地址要拦下（不能因 /64 配不上
	// IPv4 就退化成「子网不合法」——那会与「子网地址族不匹配」这条真正的理由混淆）
	cases := []struct {
		name string
		in   *NetworkCreateInput
	}{
		{name: `IPv6 栏填 IPv4 且省略位宽`, in: &NetworkCreateInput{Name: `n`, IPv6: boolPtr(true), IPv6Subnet: `10.0.0.0`}},
		{name: `IPv6 栏填带位宽的 IPv4`, in: &NetworkCreateInput{Name: `n`, IPv6: boolPtr(true), IPv6Subnet: `10.0.0.0/8`}},
		{name: `IPv4 栏填省略位宽的 IPv6`, in: &NetworkCreateInput{Name: `n`, IPv4: boolPtr(true), IPv4Subnet: `fd00::`}},
		{name: `IPv4 栏填带位宽的 IPv6`, in: &NetworkCreateInput{Name: `n`, IPv4: boolPtr(true), IPv4Subnet: `fd00::/64`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := buildNetworkCreateOptions(tc.in); err == nil {
				t.Fatalf("期望校验失败，实际通过")
			}
		})
	}
}

func TestBuildNetworkCreateOptionsSubnetDefaultBitsMasked(t *testing.T) {
	// 省略位宽且填的是主机地址时，补位宽后仍要掩成网络地址
	in := &NetworkCreateInput{Name: `bare-host`, IPv4: boolPtr(true), IPv4Subnet: `10.20.30.40`}
	opts, err := buildNetworkCreateOptions(in)
	if err != nil {
		t.Fatalf("应通过: %v", err)
	}
	if got := opts.IPAM.Config[0].Subnet.String(); strings.Compare(got, `10.20.30.0/24`) != 0 {
		t.Fatalf("未按 /24 掩码: %s", got)
	}
}

func TestBuildNetworkCreateOptionsIPv4Disabled(t *testing.T) {
	// 显式关闭 IPv4 时开关应为 false，IPv6 独立生效
	off := false
	in := &NetworkCreateInput{Name: `v6-only`, IPv4: &off, IPv6: boolPtr(true), IPv6Subnet: `fd00::/64`}
	opts, err := buildNetworkCreateOptions(in)
	if err != nil {
		t.Fatalf("应通过: %v", err)
	}
	if opts.EnableIPv4 == nil || *opts.EnableIPv4 {
		t.Fatalf("IPv4 应被显式关闭")
	}
	if opts.EnableIPv6 == nil || !*opts.EnableIPv6 {
		t.Fatalf("IPv6 应启用")
	}
	if opts.IPAM == nil || len(opts.IPAM.Config) != 1 || strings.Compare(opts.IPAM.Config[0].Subnet.String(), `fd00::/64`) != 0 {
		t.Fatalf("IPv6 子网配置错误: %+v", opts.IPAM)
	}
}

func TestBuildNetworkCreateOptionsEmptyIPAM(t *testing.T) {
	// 不勾选任何协议时不带 IPAM，交给 Docker 默认
	opts, err := buildNetworkCreateOptions(&NetworkCreateInput{Name: `n`})
	if err != nil {
		t.Fatalf("应通过: %v", err)
	}
	if opts.IPAM != nil {
		t.Fatalf("未勾选协议时不应带 IPAM: %+v", opts.IPAM)
	}
}

func TestBuildEndpointSettings(t *testing.T) {
	cases := []struct {
		name    string
		in      *NetworkConnectInput
		wantNil bool
		wantErr bool
	}{
		{name: `全空自动分配`, in: &NetworkConnectInput{Container: `web`}, wantNil: true},
		{name: `仅别名`, in: &NetworkConnectInput{Container: `web`, Aliases: []string{` web `, ``, `api`}}},
		{name: `静态 IPv4`, in: &NetworkConnectInput{Container: `web`, IPv4Address: `172.30.0.5`}},
		{name: `静态双栈`, in: &NetworkConnectInput{Container: `web`, IPv4Address: `172.30.0.5`, IPv6Address: `fd00::5`}},
		{name: `IPv4 字段填 IPv6`, in: &NetworkConnectInput{Container: `web`, IPv4Address: `fd00::5`}, wantErr: true},
		{name: `IPv6 字段填 IPv4`, in: &NetworkConnectInput{Container: `web`, IPv6Address: `172.30.0.5`}, wantErr: true},
		{name: `非法地址`, in: &NetworkConnectInput{Container: `web`, IPv4Address: `not-an-ip`}, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ep, err := buildEndpointSettings(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("期望失败，实际通过")
				}
				return
			}
			if err != nil {
				t.Fatalf("应通过: %v", err)
			}
			if tc.wantNil {
				if ep != nil {
					t.Fatalf("全空应返回 nil: %+v", ep)
				}
				return
			}
			if ep == nil {
				t.Fatalf("应有端点配置")
			}
			if strings.Compare(tc.name, `仅别名`) == 0 {
				if len(ep.Aliases) != 2 || strings.Compare(ep.Aliases[0], `web`) != 0 || strings.Compare(ep.Aliases[1], `api`) != 0 {
					t.Fatalf("别名未归一化: %v", ep.Aliases)
				}
			}
			if strings.Compare(tc.name, `静态双栈`) == 0 {
				if ep.IPAMConfig == nil || strings.Compare(ep.IPAMConfig.IPv4Address.String(), `172.30.0.5`) != 0 ||
					strings.Compare(ep.IPAMConfig.IPv6Address.String(), `fd00::5`) != 0 {
					t.Fatalf("静态地址错误: %+v", ep.IPAMConfig)
				}
			}
		})
	}
}
