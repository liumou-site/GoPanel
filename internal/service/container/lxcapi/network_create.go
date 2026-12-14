package lxcapi

// network_create.go 创建 / 修复 LXC 宿主机网络。
//
// 关键点：放行与 MASQUERADE 必须通过 iptables 落到 iptables-nft 的
// ip filter / ip nat 链，而不是再建一套 nft 表——同 hook 优先级下先注册
// 的 iptables-nft 链会先给出 verdict，后注册的规则永远不会命中。

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
)

// EnsureLXCNetwork 幂等地创建或修复 LXC 网络，返回修复后的检查结果。
func EnsureLXCNetwork(opt NetworkCreateOptions) (NetworkStatus, error) {
	o := opt.normalized()
	if err := o.validate(); err != nil {
		return NetworkStatus{}, err
	}
	if !bridgeExists(o.Bridge) {
		if out, err := runHostCommand(`ip`, `link`, `add`, o.Bridge, `type`, `bridge`); err != nil {
			return NetworkStatus{}, fmt.Errorf(`创建桥 %s 失败: %w: %s`, o.Bridge, err, strings.TrimSpace(out))
		}
	}
	status := InspectLXCNetwork(o)
	if len(status.IPv4) == 0 {
		if out, err := runHostCommand(`ip`, `addr`, `add`, o.Gateway, `dev`, o.Bridge); err != nil {
			return NetworkStatus{}, fmt.Errorf(`配置桥地址失败: %w: %s`, err, strings.TrimSpace(out))
		}
	} else if !containsCIDR(status.IPv4, o.Gateway) {
		return NetworkStatus{}, fmt.Errorf(`桥 %s 已存在且地址为 %s，与请求的网关 %s 不一致；请换桥名或使用现有网关`,
			o.Bridge, strings.Join(status.IPv4, `、`), o.Gateway)
	}
	if strings.Compare(status.State, `up`) != 0 {
		if out, err := runHostCommand(`ip`, `link`, `set`, `dev`, o.Bridge, `up`); err != nil {
			return NetworkStatus{}, fmt.Errorf(`启用桥失败: %w: %s`, err, strings.TrimSpace(out))
		}
	}
	if !ipForwardEnabled() {
		// #nosec G306 -- procfs 开关固定为 0644，内容固定为 1。
		if err := os.WriteFile(`/proc/sys/net/ipv4/ip_forward`, []byte("1\n"), 0o644); err != nil {
			return NetworkStatus{}, fmt.Errorf(`开启 IPv4 转发失败: %w`, err)
		}
	}
	if !dhcpRunning(o.Bridge) {
		if err := startBridgeDHCP(o); err != nil {
			return NetworkStatus{}, err
		}
	}
	if err := ensureBridgeFirewall(o); err != nil {
		return NetworkStatus{}, err
	}
	persistBridgeFirewall()
	return InspectLXCNetwork(o), nil
}

// validate 校验网络参数，避免把用户输入的桥名拼进系统命令或文件路径。
func (o NetworkCreateOptions) validate() error {
	if !validNetworkBridge(o.Bridge) {
		return fmt.Errorf(`桥名 %q 非法：只允许字母数字、点、下划线与连字符，最长 15 字符`, o.Bridge)
	}
	gatewayIP, network, err := net.ParseCIDR(strings.TrimSpace(o.Gateway))
	if err != nil || gatewayIP == nil || network == nil || gatewayIP.To4() == nil {
		return fmt.Errorf(`网关 %q 不是合法 IPv4 CIDR`, o.Gateway)
	}
	start := net.ParseIP(o.DHCPStart)
	end := net.ParseIP(o.DHCPEnd)
	for _, item := range []struct {
		label string
		raw   string
		ip    net.IP
	}{{`起始`, o.DHCPStart, start}, {`结束`, o.DHCPEnd, end}} {
		if item.ip == nil || item.ip.To4() == nil {
			return fmt.Errorf(`DHCP %s地址 %q 不是合法 IPv4`, item.label, item.raw)
		}
		if !network.Contains(item.ip) {
			return fmt.Errorf(`DHCP %s地址 %s 不在网关网段 %s 内`, item.label, item.ip, network.String())
		}
	}
	if bytes.Compare(start.To4(), end.To4()) > 0 {
		return fmt.Errorf(`DHCP 起始地址 %s 不能大于结束地址 %s`, start, end)
	}
	if bytes.Equal(start.To4(), gatewayIP.To4()) || bytes.Equal(end.To4(), gatewayIP.To4()) {
		return fmt.Errorf(`DHCP 地址池不能包含桥网关地址 %s`, gatewayIP)
	}
	servers := strings.Split(o.Nameserver, `,`)
	if len(servers) == 0 {
		return fmt.Errorf(`DNS 服务器不能为空`)
	}
	for _, raw := range servers {
		ip := strings.TrimSpace(raw)
		parsed := net.ParseIP(ip)
		if parsed == nil || parsed.To4() == nil {
			return fmt.Errorf(`DNS 服务器 %q 不是合法 IPv4`, ip)
		}
	}
	return nil
}

// containsCIDR 判断 ip addr 输出中是否已有请求的 CIDR。
func containsCIDR(items []string, want string) bool {
	for _, item := range items {
		if strings.Compare(strings.TrimSpace(item), want) == 0 {
			return true
		}
	}
	return false
}

// bridgeDHCPConfig 生成 GoPanel 自管 dnsmasq 的最小配置。
// DHCP 不接管 53 端口，只通过 option 6 把 DNS 下发给容器；
// GoPanel 自管 DHCP 时，外部创建且未写容器 resolv.conf 的 LXC 也能解析域名。
func bridgeDHCPConfig(o NetworkCreateOptions) string {
	o = o.normalized()
	var b strings.Builder
	b.WriteString("port=0\n")
	if servers := splitNameserverList(o.Nameserver); len(servers) > 0 {
		b.WriteString("dhcp-option=6," + strings.Join(servers, ",") + "\n")
	}
	return b.String()
}

// splitNameserverList 拆分并过滤非法地址；调用 validate 后只会保留合法 IPv4。
func splitNameserverList(raw string) []string {
	parts := strings.Split(raw, `,`)
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		ip := strings.TrimSpace(part)
		if ip == "" {
			continue
		}
		parsed := net.ParseIP(ip)
		if parsed == nil || parsed.To4() == nil {
			continue
		}
		out = append(out, parsed.String())
	}
	return out
}

// startBridgeDHCP 在桥上启动一个独立的 dnsmasq（仅 DHCP，不接管 DNS）。
func startBridgeDHCP(o NetworkCreateOptions) error {
	if err := os.MkdirAll(defaultLXCLxcConfDir, 0o755); err != nil { // #nosec G301 -- /etc/lxc 需被 lxc 工具读取。
		return fmt.Errorf(`创建 LXC 配置目录失败: %w`, err)
	}
	conf := filepath.Join(defaultLXCLxcConfDir, `gopanel-`+o.Bridge+`.conf`)
	// #nosec G304 G306 -- 文件名由已校验的桥名拼接，0644 便于排查。
	if err := os.WriteFile(conf, []byte(bridgeDHCPConfig(o)), 0o644); err != nil {
		return fmt.Errorf(`写入 dnsmasq 配置失败: %w`, err)
	}
	lease := filepath.Join(defaultLXCLeaseDir, `dnsmasq.`+o.Bridge+`.leases`)
	pid := filepath.Join(`/run`, `gopanel-lxc-`+o.Bridge+`.pid`)
	args := []string{
		`--conf-file=` + conf, `--port=0`, `--bind-interfaces`,
		`--interface=` + o.Bridge, `--listen-address=` + o.gatewayIP(),
		`--dhcp-range=` + o.DHCPStart + `,` + o.DHCPEnd,
		`--dhcp-leasefile=` + lease, `--pid-file=` + pid,
		`--dhcp-authoritative`, `--except-interface=lo`,
	}
	// #nosec G204 -- 全部参数由已校验的选项拼接，exec 不经 shell。
	if out, err := runHostCommand(`dnsmasq`, args...); err != nil {
		return fmt.Errorf(`启动 DHCP 失败: %w: %s`, err, strings.TrimSpace(out))
	}
	return nil
}

// ensureBridgeFirewall 补齐 INPUT / FORWARD / NAT 规则；每条都先 -C 再 -I，可重复执行。
func ensureBridgeFirewall(o NetworkCreateOptions) error {
	bridge := o.Bridge
	rules := [][]string{
		{`-C`, `INPUT`, `-i`, bridge, `-p`, `udp`, `--dport`, `67`, `-j`, `ACCEPT`},
		{`-C`, `FORWARD`, `-i`, bridge, `-j`, `ACCEPT`},
		{`-C`, `FORWARD`, `-o`, bridge, `-j`, `ACCEPT`},
	}
	for _, check := range rules {
		if _, err := runHostCommand(`iptables`, check...); err == nil {
			continue
		}
		add := append([]string{`-I`}, check[1:]...)
		if out, err := runHostCommand(`iptables`, add...); err != nil {
			return fmt.Errorf(`添加 LXC 放行规则失败: %w: %s`, err, strings.TrimSpace(out))
		}
	}
	network := o.networkCIDR()
	natCheck := []string{`-t`, `nat`, `-C`, `POSTROUTING`, `-s`, network, `-j`, `MASQUERADE`}
	if _, err := runHostCommand(`iptables`, natCheck...); err == nil {
		return nil
	}
	natAdd := []string{`-t`, `nat`, `-I`, `POSTROUTING`, `-s`, network, `-j`, `MASQUERADE`}
	if out, err := runHostCommand(`iptables`, natAdd...); err != nil {
		return fmt.Errorf(`添加 MASQUERADE 规则失败: %w: %s`, err, strings.TrimSpace(out))
	}
	return nil
}

// persistBridgeFirewall 若宿主使用 iptables-persistent，则把当前规则落盘，
// 避免重启后再次出现「DHCP 正常但出站全丢」。
func persistBridgeFirewall() {
	path := filepath.Join(`/etc/iptables`, `rules.v4`)
	if _, err := os.Stat(path); err != nil {
		return
	}
	out, err := runHostCommand(`iptables-save`)
	if err != nil || strings.Compare(strings.TrimSpace(out), ``) == 0 {
		return
	}
	// #nosec G304 G306 -- 固定持久化路径；0640 与既有文件权限一致。
	_ = os.WriteFile(path, []byte(out), 0o640)
}
