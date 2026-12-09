// pve.go Proxmox VE（PVE）宿主机的特殊挂载适配。
//
// PVE 上有几个目录不是「数据盘」，而是集群 / 容器服务托管的虚拟挂载：
//   - /etc/pve：pmxcfs 集群文件系统（挂载源 /dev/fuse），由 pve-cluster 在开机早期挂上，
//     节点配置随集群同步，写进 fstab 没有意义，还可能让开机卡在集群文件系统上；
//   - /var/lib/lxcfs：LXC 的虚拟化 procfs，容器运行时挂载，statfs 恒返回 0 容量；
//   - /var/lib/vz：PVE 默认存储根，常被存储插件挂成不报告容量的虚拟挂载。
//
// 它们既不参与「未写入 /etc/fstab」告警（写了也不生效），也不参与容量判定
// （128 MiB 的 pmxcfs、0 容量的 lxcfs 永远命中「可用不足 1 GiB」）。
//
// 判定只看挂载点 + 环境特征，不看文件系统类型：pmxcfs 在 /proc/mounts 里通常就写
// 作「/dev/fuse /etc/pve fuse」，和 rclone / gocryptfs 这类用户自管的 fuse 挂载完全
// 一样，凭类型区分不了——但用户自管的挂载仍有持久化意义，不能一刀切排除。
package systemcheck

import (
	"strings"
)

// pveMarkFile pmxcfs 的特征文件：只有 PVE 宿主机在 /etc/pve 下放 .version。
const pveMarkFile = `/etc/pve/.version`

// pveServiceMounts PVE 里由服务托管的虚拟挂载点（归一化后的路径）。
//
// 这些挂载开机由 pve-cluster / LXC 自己挂上，写 fstab 不生效，容量也由服务决定，
// 所以持久化与容量判定一并跳过。
var pveServiceMounts = map[string]bool{
	`/etc/pve`:       true, // pmxcfs 集群配置库
	`/var/lib/lxcfs`: true, // LXC 虚拟 procfs
}

// pveStorageMounts PVE 里由存储插件托管的目录。
//
// /var/lib/vz 是 PVE 的默认存储根，常被插件挂成不报告容量的虚拟挂载；但只要它真是
// 一块独立数据盘，漏写 fstab 照样会掉盘，所以只跳过容量判定，持久化判定保留。
var pveStorageMounts = map[string]bool{
	`/var/lib/vz`: true,
}

// isPVEServiceMount 挂载点是否为 PVE 服务托管的虚拟挂载（持久化与容量都不判）。
func isPVEServiceMount(m mountEntry) bool {
	return pveServiceMounts[normalizeMount(m.Path)]
}

// isPVEStorageMount 挂载点是否为 PVE 存储目录（只跳过容量判定）。
func isPVEStorageMount(m mountEntry) bool {
	return pveStorageMounts[normalizeMount(m.Path)]
}

// isProxmoxVE 判断当前宿主是否为 PVE。
//
// 判据是 /etc/pve/.version 可读且非空：该文件由 pve-cluster 提供，比 /etc/os-release
// 更可靠（PVE 的 os-release 里 ID 是 debian，只有新版本才带 proxmox 标识）。
//
// 结果缓存在 probe 上：一次体检里 checkFstab 与 checkDisk 都会问，没必要读两遍。
func isProxmoxVE(p *probe) bool {
	if p == nil {
		return false
	}
	if p.pve != nil {
		return *p.pve
	}
	detected := false
	if p.ReadFile != nil {
		if content, err := p.ReadFile(pveMarkFile); err == nil && strings.Compare(strings.TrimSpace(content), ``) != 0 {
			detected = true
		}
	}
	p.pve = &detected
	return detected
}

// isPVESpecialMount 挂载点是否为 PVE 相关的特殊目录（服务托管虚拟挂载 / 存储目录）。
func isPVESpecialMount(m mountEntry) bool {
	return isPVEServiceMount(m) || isPVEStorageMount(m)
}
