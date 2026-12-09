// util.go 体检包的零散工具：数字解析、格式化、平台判定。
package systemcheck

import (
	"fmt"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

// parseOctal 解析三位八进制数（/proc/mounts 的转义格式）。
func parseOctal(s string) (int64, error) {
	return strconv.ParseInt(s, 8, 16)
}

// isLinux 当前宿主是否为 Linux。
func isLinux() bool { return strings.Compare(runtime.GOOS, `linux`) == 0 }

// percent 占比（总量为 0 时返回 0）。
func percent(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return round1(float64(used) / float64(total) * 100)
}

// round1 保留一位小数。
func round1(v float64) float64 {
	return float64(int64(v*10+0.5)) / 10
}

// humanBytes 把字节数写成人读的容量（保留一位小数）。
func humanBytes(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf(`%d B`, n)
	}
	units := []string{`KB`, `MB`, `GB`, `TB`, `PB`}
	value := float64(n)
	idx := -1
	for value >= unit && idx < len(units)-1 {
		value /= unit
		idx++
	}
	return fmt.Sprintf(`%.1f %s`, value, units[idx]) // #nosec G602 -- n < unit 已提前返回，循环至少执行一次，idx 恒在 [0, len(units)-1]
}

// fstabSkip 不需要写进 fstab 的挂载源与文件系统类型。
//
// 判据：
//   - 虚拟 / 伪文件系统不可能也不需要持久化（proc、sysfs、tmpfs…）；
//   - overlay 是容器层的联合挂载，宿主重启后由容器运行时重建；
//   - 网络文件系统（nfs/cifs/sshfs）虽有持久化意义，但无对应主机配置时
//     写 fstab 反而会拖慢开机，先作为 info 提示交给用户自己决定。
var pseudoFS = map[string]bool{
	`proc`: true, `sysfs`: true, `devtmpfs`: true, `devpts`: true, `tmpfs`: true,
	`cgroup`: true, `cgroup2`: true, `securityfs`: true, `debugfs`: true,
	`tracefs`: true, `mqueue`: true, `hugetlbfs`: true, `fusectl`: true,
	`configfs`: true, `binfmt_misc`: true, `pstore`: true, `autofs`: true,
	`ramfs`: true, `bpf`: true, `nsfs`: true, `squashfs`: true, `overlay`: true,
	`rpc_pipefs`: true, `efivarfs`: true, `fuse.gvfsd-fuse`: true,
	// PVE（Proxmox VE）托管的虚拟文件系统：pmxcfs（/etc/pve）与 lxcfs 由集群 / 容器
	// 服务开机自挂载，容量与持久化都由服务自己管，写 fstab 反而会拖垮开机。
	`lxcfs`: true, `fuse.pmxcfs`: true, `fuse.lxcfs`: true,
}

// networkFS 网络文件系统（可持久化，但需要额外前提，单独提示）。
var networkFS = map[string]bool{
	`nfs`: true, `nfs4`: true, `cifs`: true, `smb3`: true, `sshfs`: true,
	`fuse.sshfs`: true, `ceph`: true, `glusterfs`: true, `9p`: true,
}

// isPseudoDevice 是否为「不该进 fstab」的挂载源。
func isPseudoDevice(device string) bool {
	switch {
	case strings.Compare(device, ``) == 0, strings.Compare(device, `none`) == 0, strings.Compare(device, `nodev`) == 0:
		return true
	case strings.HasPrefix(device, `/dev/loop`):
		return true // snap / loop 镜像，由各自运行时管理
	case strings.HasPrefix(device, `/proc/`), strings.HasPrefix(device, `/sys/`):
		return true
	}
	return false
}

// normalizeDevice 统一设备名写法，便于与 fstab 项比对。
//
// 去掉 /dev/ 前缀、解析 /dev/disk/by-uuid 这类软链到真实设备，
// 同时保留 UUID= / LABEL= 原样（fstab 里这两种写法最常见）。
func normalizeDevice(device string) string {
	d := strings.TrimSpace(device)
	if strings.Compare(d, ``) == 0 {
		return d
	}
	if strings.HasPrefix(d, `UUID=`) || strings.HasPrefix(d, `LABEL=`) ||
		strings.HasPrefix(d, `PARTUUID=`) || strings.HasPrefix(d, `PARTLABEL=`) {
		return d
	}
	return strings.TrimPrefix(d, `/dev/`)
}

// sortSlice 稳定排序（score.go 复用，避免每个文件各 import 一次 sort）。
func sortSlice[T any](s []T, less func(i, j int) bool) {
	sort.SliceStable(s, func(i, j int) bool { return less(i, j) })
}
