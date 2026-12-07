// network_test.go 虚拟网卡识别：容器 / 网桥 / VPN 隧道打 Virtual 标记，
// 物理口（eth / ens / eno / enp / wlan）不受特征串误伤。
package sysinfo

import "testing"

func TestIsVirtualNIC(t *testing.T) {
	cases := []struct {
		name string
		want bool
	}{
		{`eth0`, false},
		{`ens18`, false},
		{`eno1`, false},
		{`enp3s0`, false},
		{`wlan0`, false},
		{`eth0.100`, false}, // VLAN 子接口承载真实流量，按物理展示
		{`docker0`, true},
		{`br-f2a1b3c4d5e6`, true},
		{`veth8b2c1a0@if12`, true},
		{`podman0`, true},
		{`lxcbr0`, true},
		{`nerdctl0`, true},
		{`virbr0`, true},
		{`vnet0`, true},
		{`cni0`, true},
		{`calico1234`, true},
		{`flannel.1`, true},
		{`cilium_veth`, true},
		{`tun0`, true},
		{`wg0`, true},
		{`tailscale0`, true},
		{`gretap0`, true},
		{`dummy0`, true},
		{`vmnet1`, true},
		{`vboxnet0`, true},
		{`ifb0`, true},
	}
	for _, c := range cases {
		if got := isVirtualNIC(c.name); got != c.want {
			t.Errorf(`isVirtualNIC(%q) = %v, 期望 %v`, c.name, got, c.want)
		}
	}
}
