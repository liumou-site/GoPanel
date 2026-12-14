package lxcapi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNetworkOptionsNormalizeAndValidate(t *testing.T) {
	o := NetworkCreateOptions{}.normalized()
	if o.Bridge != DefaultLXCBridge || o.Gateway != defaultLXCAddress {
		t.Fatalf(`默认网络参数未补齐: %+v`, o)
	}
	if err := o.validate(); err != nil {
		t.Fatalf(`默认参数应合法: %v`, err)
	}
	bad := []NetworkCreateOptions{
		{Bridge: `../evil`},
		{Bridge: `br0`, Gateway: `not-a-cidr`},
		{Bridge: `br0`, DHCPStart: `10.0.3.999`},
	}
	for _, item := range bad {
		if err := item.normalized().validate(); err == nil {
			t.Fatalf(`非法参数应报错: %+v`, item)
		}
	}
}

func TestBridgeDHCPConfigIncludesDNS(t *testing.T) {
	o := NetworkCreateOptions{Bridge: `lxcbr0`, Nameserver: `223.5.5.5,119.29.29.29`}.normalized()
	body := bridgeDHCPConfig(o)
	if !strings.Contains(body, `port=0`) {
		t.Fatalf(`DHCP 配置应关闭 DNS 服务端口: %s`, body)
	}
	if !strings.Contains(body, `dhcp-option=6,223.5.5.5,119.29.29.29`) {
		t.Fatalf(`DHCP 配置未下发 DNS: %s`, body)
	}
}

func TestNetworkOptionsValidateRejectsDHCPOutsideSubnet(t *testing.T) {
	cases := []NetworkCreateOptions{
		{Bridge: `lxcbr1`, Gateway: `10.0.4.1/24`, DHCPStart: `10.0.3.2`, DHCPEnd: `10.0.4.254`},
		{Bridge: `lxcbr1`, Gateway: `10.0.4.1/24`, DHCPStart: `10.0.5.2`, DHCPEnd: `10.0.5.254`},
		{Bridge: `lxcbr1`, Gateway: `10.0.4.1/24`, DHCPStart: `10.0.4.254`, DHCPEnd: `10.0.4.2`},
		{Bridge: `lxcbr1`, Gateway: `10.0.4.1/24`, DHCPStart: `10.0.4.1`, DHCPEnd: `10.0.4.254`},
	}
	for _, item := range cases {
		if err := item.normalized().validate(); err == nil {
			t.Fatalf(`非法 DHCP 地址池应报错: %+v`, item)
		}
	}
	valid := NetworkCreateOptions{
		Bridge: `lxcbr1`, Gateway: `10.0.4.1/24`,
		DHCPStart: `10.0.4.2`, DHCPEnd: `10.0.4.254`, Nameserver: `223.5.5.5`,
	}
	if err := valid.validate(); err != nil {
		t.Fatalf(`合法自定义网络不应报错: %v`, err)
	}
}

func TestNetworkOptionsValidateRejectsBadDNS(t *testing.T) {
	o := NetworkCreateOptions{Bridge: `lxcbr0`, Nameserver: `not-an-ip`}.normalized()
	if err := o.validate(); err == nil || !strings.Contains(err.Error(), `DNS`) {
		t.Fatalf(`非法 DNS 应报错: %v`, err)
	}
}

func TestEnsureBridgeFirewallAddsMissingRules(t *testing.T) {
	original := runHostCommand
	defer func() { runHostCommand = original }()
	var calls [][]string
	runHostCommand = func(name string, args ...string) (string, error) {
		copyArgs := append([]string(nil), args...)
		calls = append(calls, append([]string{name}, copyArgs...))
		// -C 一律视为不存在，逼出 -I 添加路径。
		for _, a := range args {
			if a == `-C` {
				return ``, os.ErrNotExist
			}
		}
		return ``, nil
	}
	o := NetworkCreateOptions{Bridge: `lxcbr0`}.normalized()
	if err := ensureBridgeFirewall(o); err != nil {
		t.Fatalf(`补规则失败: %v`, err)
	}
	var forwardIn, forwardOut, masq bool
	for _, call := range calls {
		joined := strings.Join(call, ` `)
		if strings.Contains(joined, `-I FORWARD -i lxcbr0 -j ACCEPT`) {
			forwardIn = true
		}
		if strings.Contains(joined, `-I FORWARD -o lxcbr0 -j ACCEPT`) {
			forwardOut = true
		}
		if strings.Contains(joined, `-I POSTROUTING -s 10.0.3.0/24 -j MASQUERADE`) {
			masq = true
		}
	}
	if !forwardIn || !forwardOut || !masq {
		t.Fatalf(`缺少关键规则，实际调用: %v`, calls)
	}
}

func TestWriteContainerResolvConfReplacesSymlink(t *testing.T) {
	root := t.TempDir()
	t.Setenv(`LXC_PATH`, root)
	resetLXCPathForTest()
	defer resetLXCPathForTest()
	etc := filepath.Join(root, `demo`, `rootfs`, `etc`)
	if err := os.MkdirAll(etc, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(etc, `resolv.conf`)
	if err := os.Symlink(filepath.Join(root, `run`, `missing`), target); err != nil {
		t.Fatal(err)
	}
	o := CreateContainerOptions{Name: `demo`, Nameserver: `223.5.5.5`}.normalized()
	// writeContainerResolvConf 的第一个参数是 rootfs 目录本身，
	// 只有留空时才回落到 configuredRootfsDir 解析。
	if warns := writeContainerResolvConf(filepath.Join(root, `demo`, `rootfs`), o); len(warns) > 0 {
		t.Fatalf(`写入 DNS 不应告警: %v`, warns)
	}
	info, err := os.Lstat(target)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		t.Fatal(`应替换为静态文件`)
	}
	body, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `nameserver 223.5.5.5`) {
		t.Fatalf(`DNS 内容错误: %s`, body)
	}
}

func TestAdminFlagsUp(t *testing.T) {
	cases := []struct {
		raw  string
		up   bool
		ok   bool
		name string
	}{
		{`0x1003`, true, true, `管理态 up 且无 carrier`},
		{`0x1002`, false, true, `管理态 down`},
		{`0x8003`, true, true, `带 BROADCAST 的 up`},
		{``, false, false, `空值回落 operstate`},
		{`bad`, false, false, `非法值回落 operstate`},
	}
	for _, tc := range cases {
		up, ok := adminFlagsUp(tc.raw)
		if up != tc.up || ok != tc.ok {
			t.Errorf(`%s: adminFlagsUp(%q) = (%v,%v)，期望 (%v,%v)`, tc.name, tc.raw, up, ok, tc.up, tc.ok)
		}
	}
}
