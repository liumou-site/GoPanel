package lxcapi

// create_config.go 把创建参数写成 LXC 容器配置，并写入容器内 DNS。
//
// lxc-create 生成的模板配置只保证容器能起来，资源限额、主机名、桥接网卡
// 都需要二次改写。这里采用“先删除受管键、再追加”的方式，避免同一键出现
// 多行导致 LXC 取到旧值；模板自带的 include、apparmor、tty 等行原样保留。

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// managedConfigPrefixes 创建流程会重写的配置键前缀。
var managedConfigPrefixes = []string{
	`lxc.uts.name`,
	`lxc.rootfs`,
	`lxc.cgroup`,
	`lxc.cgroup2`,
	`lxc.net.`,
	`lxc.start.auto`,
	`lxc.start.delay`,
}

// applyCreateConfig 按创建参数改写容器 config。
func applyCreateConfig(name string, o CreateContainerOptions) error {
	cfgPath := filepath.Join(lxcPath(), name, `config`)
	// #nosec G304 -- 路径由固定 LXC 目录与已校验容器名拼接。
	old, err := os.ReadFile(cfgPath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf(`读取 LXC 配置失败: %w`, err)
	}
	kept := filterConfigLines(string(old))
	merged := strings.Join(append(kept, buildConfigLines(o)...), "\n") + "\n"
	// #nosec G304 G306 -- 固定 LXC 目录内的容器配置；0640 供 LXC 同组读取。
	if err := os.WriteFile(cfgPath, []byte(merged), 0o640); err != nil {
		return fmt.Errorf(`写入 LXC 配置失败: %w`, err)
	}
	return nil
}

// filterConfigLines 去掉受管键，保留注释、include 与其他自定义行。
func filterConfigLines(text string) []string {
	var kept []string
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.Compare(trimmed, ``) == 0 {
			continue
		}
		if strings.HasPrefix(trimmed, `#`) {
			kept = append(kept, line)
			continue
		}
		key := strings.TrimSpace(strings.SplitN(trimmed, `=`, 2)[0])
		if isManagedKey(key) {
			continue
		}
		kept = append(kept, line)
	}
	return kept
}

func isManagedKey(key string) bool {
	for _, prefix := range managedConfigPrefixes {
		if strings.Compare(key, prefix) == 0 || strings.HasPrefix(key, prefix+`.`) ||
			(strings.Compare(prefix, `lxc.net.`) == 0 && strings.HasPrefix(key, `lxc.net.`)) {
			return true
		}
	}
	return false
}

// buildConfigLines 生成资源、主机名、网络与自启配置行。
func buildConfigLines(o CreateContainerOptions) []string {
	lines := []string{
		`lxc.uts.name = ` + o.Hostname,
		// rootfs 统一由创建流程接管：系统磁盘模式指向 ext4 镜像文件
		// （LXC 对文件型 rootfs 自动 loop 挂载），目录模式显式声明 dir: 前缀。
		rootfsConfigLine(o),
	}
	if v := o.memoryBytes(); v > 0 {
		lines = append(lines, `lxc.cgroup2.memory.max = `+strconv.FormatInt(v, 10))
		// memory.high 略低于 hard limit，让内核提前回收，避免直接 OOM kill。
		lines = append(lines, `lxc.cgroup2.memory.high = `+strconv.FormatInt(v*99/100, 10))
	}
	if v := o.swapBytes(); v > 0 {
		lines = append(lines, `lxc.cgroup2.memory.swap.max = `+strconv.FormatInt(v, 10))
	}
	if set := o.cpusetExpr(); strings.Compare(set, ``) != 0 {
		lines = append(lines, `lxc.cgroup2.cpuset.cpus = `+set)
	}
	if o.OnBoot {
		lines = append(lines, startupConfigLines(startupSpec{
			OnBoot: true, Order: o.StartOrder, DelaySeconds: defaultStartupDelay,
		})...)
	}
	lines = append(lines, networkConfigLines(o)...)
	lines = append(lines, createDiskMountLines(o.DiskDir, o.ContainerID, o.Disks)...)
	lines = append(lines, createBindMountLines(o.Binds)...)
	return lines
}

// networkConfigLines 生成 lxc.net.0.* 配置；mode=none 时不配置网卡。
func networkConfigLines(o CreateContainerOptions) []string {
	net := o.Network
	if net == nil || strings.Compare(net.Mode, NetModeNone) == 0 || strings.Compare(net.Bridge, ``) == 0 {
		return []string{`lxc.net.0.type = empty`}
	}
	linkType := net.LinkType
	if strings.Compare(linkType, ``) == 0 {
		linkType = LinkTypeVeth
	}
	lines := []string{
		`lxc.net.0.type = ` + linkType,
		`lxc.net.0.link = ` + net.Bridge,
		`lxc.net.0.name = eth0`,
		`lxc.net.0.flags = up`,
	}
	if strings.Compare(linkType, LinkTypeMacvlan) == 0 {
		// bridge 模式允许同一物理网卡上的多个 macvlan 彼此通信；默认的
		// private 模式会隔离子网内的容器，不适合交付给业务使用。
		lines = append(lines, `lxc.net.0.macvlan.mode = bridge`)
	}
	if strings.Compare(net.MAC, ``) != 0 {
		lines = append(lines, `lxc.net.0.hwaddr = `+net.MAC)
	}
	if net.MTU > 0 {
		lines = append(lines, `lxc.net.0.mtu = `+strconv.Itoa(net.MTU))
	}
	if net.VLAN > 0 {
		lines = append(lines, `lxc.net.0.vlan_id = `+strconv.Itoa(net.VLAN))
	}
	if strings.Compare(net.Mode, NetModeStatic) == 0 {
		lines = append(lines,
			`lxc.net.0.ipv4.address = `+net.IP,
			`lxc.net.0.ipv4.gateway = `+net.Gateway,
		)
	}
	return lines
}

// rootfsConfigLine 生成 rootfs 配置行：系统磁盘模式（RootfsSizeGB > 0）
// 指向 ext4 稀疏镜像；目录模式指向统一磁盘目录下的 rootfs 子目录。
func rootfsConfigLine(o CreateContainerOptions) string {
	if o.RootfsSizeGB > 0 && o.ContainerID > 0 {
		return `lxc.rootfs.path = ` + rootfsImageFileAt(o.DiskDir, o.ContainerID)
	}
	if o.ContainerID > 0 {
		return `lxc.rootfs.path = dir:` + containerRootfsPathAt(o.DiskDir, o.ContainerID)
	}
	return ``
}

// writeContainerResolvConf 在容器 rootfs 内写入 /etc/resolv.conf。
//
// PVE 在创建阶段就把 nameserver / searchdomain 落到容器内，而不是只记在
// 宿主配置里；容器启动后 DNS 立即可用。rootfs 结构异常时返回告警而不阻塞创建。
// rootfsDir 由调用方显式传入：目录模式为 rootfs 目录，系统磁盘模式为
// 创建期间保持挂载的挂载点。
func writeContainerResolvConf(rootfsDir string, o CreateContainerOptions) []string {
	ns := strings.TrimSpace(o.Nameserver)
	search := strings.TrimSpace(o.SearchDomain)
	if strings.Compare(ns, ``) == 0 && strings.Compare(search, ``) == 0 {
		return nil
	}
	rootfs := rootfsDir
	if strings.Compare(rootfs, ``) == 0 {
		rootfs = configuredRootfsDir(o.Name)
	}
	if _, err := os.Stat(rootfs); err != nil {
		return []string{`容器 rootfs 不存在，跳过 DNS 写入`}
	}
	var b strings.Builder
	if strings.Compare(search, ``) != 0 {
		b.WriteString(`search ` + search + "\n")
	}
	if strings.Compare(ns, ``) != 0 {
		b.WriteString(`nameserver ` + ns + "\n")
	}
	path := filepath.Join(rootfs, `etc`, `resolv.conf`)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { // #nosec G301 -- 容器内 /etc 需对其他用户可读，0755 与发行版一致。
		return []string{`写入 DNS 失败: ` + err.Error()}
	}
	// Debian trixie 等镜像把 /etc/resolv.conf 做成指向 /run/systemd/resolve 的
	// 符号链接；创建阶段目标目录还不存在，直接 WriteFile 会静默失败。这里
	// 替换为静态文件，systemd-resolved 也不会再覆盖它。
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		if err := os.Remove(path); err != nil {
			return []string{`替换 resolv.conf 符号链接失败: ` + err.Error()}
		}
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil { // #nosec G304 G306 -- 容器 rootfs 内的标准路径，0644 与容器默认一致。
		return []string{`写入 DNS 失败: ` + err.Error()}
	}
	return nil
}
