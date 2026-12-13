package lxcapi

import (
	"net"
	"strings"
	"testing"
)

func TestCreateOptionsNormalizeDefaults(t *testing.T) {
	opt := CreateContainerOptions{Name: `demo`, ImageID: `alpine/3.21/amd64/default`}
	o := opt.normalized()
	if o.Cores != defaultCores || o.MemoryMB != defaultMemoryMB || o.SwapMB != defaultSwapMB {
		t.Fatalf(`默认资源未补齐: %+v`, o)
	}
	if strings.Compare(o.Hostname, `demo`) != 0 {
		t.Fatalf(`主机名应回落为容器名: %q`, o.Hostname)
	}
	if o.Network == nil || strings.Compare(o.Network.Mode, NetModeDHCP) != 0 {
		t.Fatalf(`网络应默认 DHCP: %+v`, o.Network)
	}
	if ip := net.ParseIP(o.Nameserver); ip == nil || ip.To4() == nil {
		t.Fatalf(`未显式传 DNS 时应补齐合法 IPv4 nameserver: %q`, o.Nameserver)
	}

	odd := CreateContainerOptions{Name: `demo`, ImageID: `x`, Cores: 3, MemoryMB: 1001, SwapMB: 511}
	n := odd.normalized()
	if n.Cores != 4 || n.MemoryMB != 1002 || n.SwapMB != 512 {
		t.Fatalf(`奇数资源应取偶数: %+v`, n)
	}
}

func TestCreateOptionsValidate(t *testing.T) {
	cases := []struct {
		name string
		opt  CreateContainerOptions
		want string
	}{
		{`非法容器名`, CreateContainerOptions{Name: `bad name`, Hostname: `x`}, `容器名非法`},
		{`容器名以符号开头`, CreateContainerOptions{Name: `-bad`, Hostname: `x`}, `容器名非法`},
		{`容器名超长`, CreateContainerOptions{Name: strings.Repeat(`a`, 129), Hostname: `x`}, `容器名非法`},
		{`非法主机名`, CreateContainerOptions{Name: `ok`, Hostname: `Bad_Host`}, `主机名`},
		{`静态缺网关`, CreateContainerOptions{Name: `ok`, Hostname: `ok`,
			Network: &NetworkOptions{Mode: NetModeStatic, IP: `10.0.0.5/24`}}, `必须同时填写`},
		{`静态 IP 非 CIDR`, CreateContainerOptions{Name: `ok`, Hostname: `ok`,
			Network: &NetworkOptions{Mode: NetModeStatic, IP: `10.0.0.5`, Gateway: `10.0.0.1`}}, `CIDR`},
		{`DHCP 带静态`, CreateContainerOptions{Name: `ok`, Hostname: `ok`,
			Network: &NetworkOptions{Mode: NetModeDHCP, IP: `10.0.0.5/24`}}, `不能指定静态`},
		{`非法 VLAN`, CreateContainerOptions{Name: `ok`, Hostname: `ok`,
			Network: &NetworkOptions{Mode: NetModeDHCP, VLAN: 5000}}, `VLAN`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.opt.normalized().validate()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf(`期望错误包含 %q，实际 %v`, tc.want, err)
			}
		})
	}
	legal := CreateContainerOptions{Name: `ok`, Hostname: `ok`,
		Network: &NetworkOptions{Mode: NetModeStatic, IP: `10.0.0.5/24`, Gateway: `10.0.0.1`, VLAN: 100}}
	if err := legal.normalized().validate(); err != nil {
		t.Fatalf(`合法参数不应报错: %v`, err)
	}
}

func TestFilterConfigLinesDropsManagedKeys(t *testing.T) {
	text := `# 模板注释
lxc.include = /usr/share/lxc/config/common.conf
lxc.uts.name = old
lxc.rootfs.path = dir:/var/lib/lxc/demo/rootfs
lxc.net.0.type = veth
lxc.net.0.link = lxcbr0
lxc.net.1.type = veth
lxc.cgroup2.memory.max = 1024
lxc.cgroup.memory.limit_in_bytes = 1024
lxc.apparmor.profile = generated
`
	kept := filterConfigLines(text)
	joined := strings.Join(kept, "\n")
	for _, want := range []string{`# 模板注释`, `lxc.include`, `lxc.rootfs.path`, `lxc.apparmor.profile`} {
		if !strings.Contains(joined, want) {
			t.Fatalf(`应保留 %q: %s`, want, joined)
		}
	}
	for _, drop := range []string{`lxc.uts.name`, `lxc.net.`, `lxc.cgroup`} {
		if strings.Contains(joined, drop) {
			t.Fatalf(`应删除 %q: %s`, drop, joined)
		}
	}
}

func TestBuildConfigLinesIncludesResourceAndNetwork(t *testing.T) {
	o := CreateContainerOptions{
		Name: `demo`, Hostname: `demo-host`, Cores: 2, MemoryMB: 512, SwapMB: 512, OnBoot: true,
		Network: &NetworkOptions{Bridge: `vmbr0`, Mode: NetModeStatic,
			IP: `192.168.1.20/24`, Gateway: `192.168.1.1`, VLAN: 10, MTU: 1500, MAC: `BC:24:11:00:00:01`},
	}.normalized()
	lines := strings.Join(buildConfigLines(o), "\n")
	checks := []string{
		`lxc.uts.name = demo-host`,
		`lxc.cgroup2.memory.max = 536870912`,
		`lxc.cgroup2.memory.swap.max = 536870912`,
		`lxc.cgroup2.cpuset.cpus = 0-1`,
		`lxc.start.auto = 1`,
		`lxc.net.0.link = vmbr0`,
		`lxc.net.0.vlan_id = 10`,
		`lxc.net.0.mtu = 1500`,
		`lxc.net.0.hwaddr = BC:24:11:00:00:01`,
		`lxc.net.0.ipv4.address = 192.168.1.20/24`,
		`lxc.net.0.ipv4.gateway = 192.168.1.1`,
	}
	for _, want := range checks {
		if !strings.Contains(lines, want) {
			t.Fatalf(`配置缺少 %q:\n%s`, want, lines)
		}
	}
}

func TestBuildConfigLinesWithoutNetwork(t *testing.T) {
	o := CreateContainerOptions{Name: `demo`, Hostname: `demo`,
		Network: &NetworkOptions{Mode: NetModeNone}}.normalized()
	lines := strings.Join(buildConfigLines(o), "\n")
	if !strings.Contains(lines, `lxc.net.0.type = empty`) {
		t.Fatalf(`无网络应写 empty 网卡: %s`, lines)
	}
	if strings.Contains(lines, `lxc.net.0.link`) {
		t.Fatalf(`无网络不应写 link: %s`, lines)
	}
}

func TestPreflightRejectsDuplicateContainerName(t *testing.T) {
	setupFakeLXC(t)
	res := PreflightContainer(CreateContainerOptions{
		Name: `alpha`, ImageID: `local/missing`, Network: &NetworkOptions{Mode: NetModeNone},
	})
	if res.OK {
		t.Fatalf(`重名容器预检应失败: %+v`, res.Items)
	}
	var found bool
	for _, item := range res.Items {
		if strings.Compare(item.Key, `name`) == 0 && strings.Compare(item.Level, checkError) == 0 {
			found = true
		}
	}
	if !found {
		t.Fatalf(`应返回重名错误项: %+v`, res.Items)
	}
}
