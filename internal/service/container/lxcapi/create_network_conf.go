// create_network_conf.go 创建阶段写入容器内的 systemd-networkd 配置。
//
// LXC 5.0 的 lxc.net.0.ipv4.address 在 macvlan 网卡上不会落到容器 netns，
// 只依赖宿主配置会出现“容器运行但 eth0 没有地址”。这里按 DHCP / 静态模式
// 直接写容器内 /etc/systemd/network/eth0.network，让 systemd-networkd 在
// 启动阶段完成地址配置；非 systemd 镜像跳过并返回告警。

package lxcapi

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// writeContainerNetworkConf 写入容器内 eth0 的 DHCP / 静态配置。
func writeContainerNetworkConf(name string, o CreateContainerOptions) []string {
	net := o.Network
	if net == nil || strings.Compare(net.Mode, NetModeNone) == 0 {
		return nil
	}
	rootfs := configuredRootfsDir(name)
	if _, err := os.Stat(rootfs); err != nil {
		return []string{`容器 rootfs 不存在，跳过网卡配置`}
	}
	if _, err := os.Stat(filepath.Join(rootfs, `etc`, `systemd`, `system`)); err != nil {
		return []string{`镜像未使用 systemd-networkd，静态地址交由镜像自身网络配置处理`}
	}
	dir := filepath.Join(rootfs, `etc`, `systemd`, `network`)
	if err := os.MkdirAll(dir, 0o755); err != nil { // #nosec G301 -- 容器内标准目录需可读。
		return []string{`写入网卡配置失败: ` + err.Error()}
	}
	path := filepath.Join(dir, `eth0.network`)
	if err := os.WriteFile(path, []byte(containerNetworkConf(net)), 0o644); err != nil { // #nosec G306 -- 容器内标准配置权限。
		return []string{`写入网卡配置失败: ` + err.Error()}
	}
	return nil
}

// containerNetworkConf 生成 systemd-networkd 的 eth0 配置。
func containerNetworkConf(net *NetworkOptions) string {
	var b strings.Builder
	b.WriteString("[Match]\nName=eth0\n\n[Network]\n")
	if strings.Compare(net.Mode, NetModeStatic) == 0 {
		b.WriteString(`Address=` + net.IP + "\n")
		b.WriteString(`Gateway=` + net.Gateway + "\n")
	} else {
		b.WriteString("DHCP=yes\n")
		b.WriteString("\n[DHCPv4]\nUseDomains=true\nUseMTU=true\n\n[DHCP]\nClientIdentifier=mac\n")
	}
	return b.String()
}

// containerNetworkConfSummary 返回便于日志展示的网卡配置摘要。
func containerNetworkConfSummary(net *NetworkOptions) string {
	if net == nil || strings.Compare(net.Mode, NetModeNone) == 0 {
		return `无网络`
	}
	if strings.Compare(net.Mode, NetModeStatic) == 0 {
		return fmt.Sprintf(`eth0 静态 %s，网关 %s`, net.IP, net.Gateway)
	}
	return `eth0 DHCP`
}
