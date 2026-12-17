package lxcapi

import (
	"net"
	"strings"
	"testing"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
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
	if strings.Compare(o.Network.LinkType, LinkTypeVeth) != 0 {
		t.Fatalf(`网卡类型应默认 veth: %+v`, o.Network)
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

func TestCreateOptionsStartupNormalize(t *testing.T) {
	on := CreateContainerOptions{Name: `demo`, OnBoot: true}.normalized()
	if on.StartOrder != containermodel.LXCStartOrderDefault {
		t.Fatalf(`开启自启应补默认顺序: %+v`, on)
	}
	off := CreateContainerOptions{Name: `demo`, OnBoot: false, StartOrder: 35}.normalized()
	if off.StartOrder != 0 {
		t.Fatalf(`关闭自启应清空顺序: %+v`, off)
	}
	bad := CreateContainerOptions{Name: `demo`, OnBoot: true, StartOrder: 101}.normalized()
	if err := bad.validate(); err == nil {
		t.Fatal(`启动顺序 101 应被拒绝`)
	}
}

func TestCreateOptionsDiskTargetAutoAttach(t *testing.T) {
	o := CreateContainerOptions{Name: `demo`, Disks: []containermodel.CreateDiskOptions{{Name: ` data `, Target: ` /mnt/data `}}}.normalized()
	if len(o.Disks) != 1 || !o.Disks[0].Attach {
		t.Fatalf(`目标路径非空应自动挂载: %+v`, o.Disks)
	}
	if strings.Compare(o.Disks[0].Name, `data`) != 0 || strings.Compare(o.Disks[0].Target, `/mnt/data`) != 0 {
		t.Fatalf(`磁盘名与目标应去除空白: %+v`, o.Disks[0])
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
		{`macvlan 缺网卡`, CreateContainerOptions{Name: `ok`, Hostname: `ok`,
			Network: &NetworkOptions{Mode: NetModeDHCP, LinkType: LinkTypeMacvlan}}, `必须选择`},
		{`macvlan 带 VLAN`, CreateContainerOptions{Name: `ok`, Hostname: `ok`,
			Network: &NetworkOptions{Mode: NetModeDHCP, LinkType: LinkTypeMacvlan, Bridge: `enp4s3`, VLAN: 100}}, `不支持 VLAN`},
		{`未知网卡类型`, CreateContainerOptions{Name: `ok`, Hostname: `ok`,
			Network: &NetworkOptions{Mode: NetModeDHCP, LinkType: `tap`, Bridge: `lxcbr0`}}, `网卡类型`},
		{`相对存储目录`, CreateContainerOptions{Name: `ok`, Hostname: `ok`, DiskDir: `relative/lxc`}, `绝对路径`},
		{`根目录作为存储目录`, CreateContainerOptions{Name: `ok`, Hostname: `ok`, DiskDir: `/`}, `不能是根目录`},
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
	legalMacvlan := CreateContainerOptions{Name: `ok`, Hostname: `ok`,
		Network: &NetworkOptions{Mode: NetModeDHCP, LinkType: LinkTypeMacvlan, Bridge: `enp4s3`}}
	if err := legalMacvlan.normalized().validate(); err != nil {
		t.Fatalf(`合法 macvlan 参数不应报错: %v`, err)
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
	// lxc.rootfs.path 由创建流程按系统磁盘/目录模式重写，模板里的同名键必须清掉，
	// 否则容器会带着两条 rootfs 声明启动。
	for _, want := range []string{`# 模板注释`, `lxc.include`, `lxc.apparmor.profile`} {
		if !strings.Contains(joined, want) {
			t.Fatalf(`应保留 %q: %s`, want, joined)
		}
	}
	for _, drop := range []string{`lxc.uts.name`, `lxc.rootfs.`, `lxc.net.`, `lxc.cgroup`} {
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
		`lxc.start.order = 100`,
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

func TestBuildConfigLinesMacvlan(t *testing.T) {
	o := CreateContainerOptions{Name: `demo`, Hostname: `demo`,
		Network: &NetworkOptions{LinkType: LinkTypeMacvlan, Bridge: `enp4s3`, Mode: NetModeDHCP},
	}.normalized()
	lines := strings.Join(buildConfigLines(o), "\n")
	for _, want := range []string{
		`lxc.net.0.type = macvlan`,
		`lxc.net.0.link = enp4s3`,
		`lxc.net.0.macvlan.mode = bridge`,
	} {
		if !strings.Contains(lines, want) {
			t.Fatalf(`macvlan 配置缺少 %q:\n%s`, want, lines)
		}
	}
	if strings.Contains(lines, `lxc.net.0.ipv4.address`) {
		t.Fatalf(`DHCP macvlan 不应写静态地址: %s`, lines)
	}
}

func TestContainerNetworkConf(t *testing.T) {
	static := containerNetworkConf(&NetworkOptions{
		Mode: NetModeStatic, IP: `10.1.33.250/24`, Gateway: `10.1.33.1`,
	})
	for _, want := range []string{`[Match]`, `Name=eth0`, `Address=10.1.33.250/24`, `Gateway=10.1.33.1`} {
		if !strings.Contains(static, want) {
			t.Fatalf(`静态网卡配置缺少 %q:\n%s`, want, static)
		}
	}
	if strings.Contains(static, `DHCP=yes`) {
		t.Fatalf(`静态网卡配置不应开启 DHCP:\n%s`, static)
	}
	dhcp := containerNetworkConf(&NetworkOptions{Mode: NetModeDHCP})
	for _, want := range []string{`DHCP=yes`, `UseDomains=true`, `ClientIdentifier=mac`} {
		if !strings.Contains(dhcp, want) {
			t.Fatalf(`DHCP 网卡配置缺少 %q:\n%s`, want, dhcp)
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

func TestApplyNetworkPlanWritesResolvedBridge(t *testing.T) {
	o := CreateContainerOptions{Name: `demo`, ImageID: `x`}.normalized()
	applyNetworkPlan(&o, PreflightPlan{LinkType: LinkTypeVeth, Bridge: `lxcbr0`})
	if o.Network == nil || strings.Compare(o.Network.Bridge, `lxcbr0`) != 0 {
		t.Fatalf(`预检解析桥未回写: %+v`, o.Network)
	}
	lines := strings.Join(buildConfigLines(o), "\n")
	for _, want := range []string{`lxc.net.0.type = veth`, `lxc.net.0.link = lxcbr0`} {
		if !strings.Contains(lines, want) {
			t.Fatalf(`配置缺少 %q:\n%s`, want, lines)
		}
	}
	empty := CreateContainerOptions{Name: `demo`, ImageID: `x`, Network: &NetworkOptions{Mode: NetModeNone}}.normalized()
	applyNetworkPlan(&empty, PreflightPlan{})
	if lines := strings.Join(buildConfigLines(empty), "\n"); !strings.Contains(lines, `lxc.net.0.type = empty`) {
		t.Fatalf(`不使用网络时不应写入桥:\n%s`, lines)
	}
}
