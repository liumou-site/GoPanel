// disk.go 磁盘使用率采集（df 优先，/proc/mounts 兜底）。
package sysinfo

import (
	"os"
	"strconv"
	"strings"
)

// collectDisks 采集磁盘使用率。
// 优先使用 df 输出（可覆盖 fuse / nfs 等 Statfs 受限场景），
// df 不可用时回退到 /proc/mounts + Statfs。
func collectDisks(m *Metrics) {
	disks := dfDisks()
	if len(disks) == 0 {
		disks = statfsDisks(defaultDiskQuery())
	}
	if len(disks) == 0 {
		m.Warnings = append(m.Warnings, `未能采集磁盘信息（/proc/mounts 与 df 均不可用）`)
		return
	}
	total, used, free := uint64(0), uint64(0), uint64(0)
	for i := range disks {
		total += disks[i].Total
		used += disks[i].Used
		free += disks[i].Free
	}
	m.Disks = disks
	m.DiskTotal = Usage{
		Total:     total,
		Used:      used,
		Free:      free,
		Percent:   percent(used, total),
		Available: total > 0,
	}
}

// listMounts 解析 /proc/mounts，返回需要统计的真实文件系统挂载点。
//
// 会过滤两类干扰项：
//   - 虚拟文件系统（tmpfs / proc / cgroup 等，见 keepFilesystem）；
//   - 单文件 bind 挂载（容器内大量存在，如 /etc/hosts、/etc/resolv.conf、
//     /usr/sbin/docker-init），它们在 /proc/mounts 中真实存在但并非磁盘分区。
func listMounts() []Disk {
	result := make([]Disk, 0, 8)
	for _, line := range readLines(`/proc/mounts`) {
		fields := splitFields(line)
		if len(fields) < 3 {
			continue
		}
		device, mount, fsType := fields[0], unescapeMount(fields[1]), fields[2]
		if !keepFilesystem(device, fsType) {
			continue
		}
		if !isMountDir(mount) {
			continue // 单文件 bind 挂载（非目录）不参与磁盘统计
		}
		result = append(result, Disk{Device: device, Mount: mount, FSType: fsType})
	}
	return result
}

// pseudoFilesystems 无需统计的虚拟文件系统
var pseudoFilesystems = map[string]bool{
	`proc`: true, `sysfs`: true, `devtmpfs`: true, `devpts`: true, `tmpfs`: true,
	`cgroup`: true, `cgroup2`: true, `overlay`: false, `securityfs`: true,
	`debugfs`: true, `tracefs`: true, `mqueue`: true, `hugetlbfs`: true,
	`fusectl`: true, `configfs`: true, `binfmt_misc`: true, `pstore`: true,
	`autofs`: true, `ramfs`: true, `bpf`: true, `nsfs`: true, `squashfs`: true,
}

// keepFilesystem 过滤掉虚拟文件系统（tmpfs / proc / cgroup 等）
func keepFilesystem(device, fsType string) bool {
	if skip, ok := pseudoFilesystems[fsType]; ok {
		return !skip
	}
	return strings.HasPrefix(device, `/dev/`) || strings.Contains(device, `:`)
}

// unescapeMount 还原 mountinfo 中的八进制转义（如 \040 表示空格）
func unescapeMount(mount string) string {
	if !strings.Contains(mount, `\`) {
		return mount
	}
	var b strings.Builder
	for i := 0; i < len(mount); i++ {
		if mount[i] == '\\' && i+3 < len(mount) {
			if v, err := strconv.ParseUint(mount[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(v))
				i += 3
				continue
			}
		}
		b.WriteByte(mount[i])
	}
	return b.String()
}

// isMountDir 判断挂载点是否为目录（单文件 bind 挂载返回 false）
func isMountDir(path string) bool {
	return isDir(path)
}

// isDir 检查路径是否为目录（供挂载点校验）
func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info != nil && info.IsDir()
}
