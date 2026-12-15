package sysinfo

import (
	"sort"
	"strings"
)

// dfDisks 解析 df -P -k 输出（列：设备 总块数 已用 可用 使用率 挂载点）
//
// 说明：df 的默认列表会因设备不同而变化（容器/bind 挂载下经常出现同一
// 文件系统挂着多个路径、或 tmpfs 等虚拟设备），因此这里先解析全部行，
// 再统一过滤并去重，保证仪表盘展示的是「真实磁盘」。
func dfDisks() []Disk {
	if !commandExists(`df`) {
		return nil
	}
	raw := output(`df`, `-P`, `-k`)
	if strings.Compare(raw, ``) == 0 {
		return nil
	}
	all := parseDF(raw)
	if len(all) == 0 {
		return nil
	}
	return refineDisks(fillFSType(all))
}

// parseDF 逐行解析 df 输出（跳过表头与格式不合法的行）
func parseDF(raw string) []Disk {
	lines := strings.Split(raw, "\n")
	result := make([]Disk, 0, len(lines))
	for i, line := range lines {
		if i == 0 || strings.Compare(strings.TrimSpace(line), ``) == 0 {
			continue // 表头 / 空行
		}
		fields := splitFields(line)
		if len(fields) < 6 {
			continue // 设备名含空格时 df 会折行，直接跳过
		}
		total := parseUint(fields[1]) * 1024
		if total == 0 {
			continue
		}
		used := parseUint(fields[2]) * 1024
		free := parseUint(fields[3]) * 1024
		result = append(result, Disk{
			Device:    fields[0],
			Mount:     strings.Join(fields[5:], ` `),
			Total:     total,
			Used:      used,
			Free:      free,
			Percent:   percent(used, total),
			Available: true,
		})
	}
	return result
}

// fillFSType 依据挂载点补齐文件系统类型（df 的可移植输出不含该列）
func fillFSType(disks []Disk) []Disk {
	if len(disks) == 0 {
		return disks
	}
	types := make(map[string]string, 8)
	for _, mount := range listMounts() {
		types[mount.Mount] = mount.FSType
	}
	for i := range disks {
		disks[i].FSType = types[disks[i].Mount]
	}
	return disks
}

// maxDiskRows 仪表盘最多展示的磁盘条目数（避免挂载点过多时列表过长）
const maxDiskRows = 10

// refineDisks 过滤虚拟文件系统与容器 bind 挂载，按文件系统去重，
// 最后按容量倒序截断（仪表盘只需展示容量最大的若干条）。
//
// 之所以按文件系统去重：同一块磁盘既可能被 bind 到多个路径，也可能同时
// 以 /dev/vdb 和 Docker overlay 的形式出现在 df 中。设备名不同但 Fsid
// 相同，若只按设备名去重，容量会被重复累加（首页磁盘总量翻倍）。
func refineDisks(disks []Disk) []Disk {
	return refineDisksWith(disks, realMountPoints(), diskFsKey)
}

// refineDisksWith 可注入文件系统标识与真实挂载点集合，便于单元测试。
func refineDisksWith(disks []Disk, roots map[string]bool, fsKey func(string) string) []Disk {
	byFS := make(map[string]Disk, len(disks))
	order := make([]string, 0, len(disks))
	for _, disk := range disks {
		if !keepFilesystem(disk.Device, disk.FSType) || !isMountPoint(disk.Mount, roots) {
			continue
		}
		key := `dev:` + disk.Device
		if id := fsKey(disk.Mount); strings.Compare(id, ``) != 0 {
			key = `fs:` + id
		}
		// 优先保留 /proc/mounts 中的真实挂载点，bind 挂载仅作备选
		isRoot := roots[disk.Mount]
		prev, exists := byFS[key]
		if !exists {
			byFS[key] = prepareDisk(disk, isRoot)
			order = append(order, key)
			continue
		}
		if betterMount(disk, prev, isRoot) {
			byFS[key] = prepareDisk(disk, isRoot)
		}
	}
	result := make([]Disk, 0, len(order))
	for _, key := range order {
		result = append(result, byFS[key])
	}
	result = mergeOverlayByCapacity(result)
	sort.Slice(result, func(i, j int) bool {
		return result[i].Total > result[j].Total
	})
	if len(result) > maxDiskRows {
		result = result[:maxDiskRows]
	}
	return result
}

// diskCapacityKey 容量指纹：同一底层分区的多次挂载/overlay 实例看到的
// total/used/free 完全一致
type diskCapacityKey struct {
	total uint64
	used  uint64
	free  uint64
}

// mergeOverlayByCapacity 作为 Fsid 去重之外的最后一道保险。
//
// 某些内核给每个 overlay 挂载生成独立 f_fsid，且 upperdir 不在当前命名空间
// 可访问路径中时，Fsid 解析会失败；但同属一个分区的 overlay 挂载容量数据
// 与真实分区完全一致。这里仅把 overlay 条目与容量指纹相同的条目合并，
// 两块容量数据恰好一样的物理盘不会互相合并。
func mergeOverlayByCapacity(disks []Disk) []Disk {
	byCap := make(map[diskCapacityKey]int, len(disks))
	kept := make([]Disk, 0, len(disks))
	for _, disk := range disks {
		key := diskCapacityKey{total: disk.Total, used: disk.Used, free: disk.Free}
		if idx, exists := byCap[key]; exists {
			prev := kept[idx]
			if isOverlayDisk(disk) || isOverlayDisk(prev) {
				if betterMount(disk, prev, disk.RealMount) {
					kept[idx] = disk
				}
				continue
			}
		} else {
			byCap[key] = len(kept)
		}
		kept = append(kept, disk)
	}
	return kept
}

// isOverlayDisk 判断条目是否为 overlay / fuse-overlayfs 挂载
func isOverlayDisk(disk Disk) bool {
	fsType := strings.ToLower(strings.TrimSpace(disk.FSType))
	device := strings.ToLower(strings.TrimSpace(disk.Device))
	return strings.Contains(fsType, `overlay`) || strings.Contains(device, `overlay`)
}

// prepareDisk 记录该条目是否为真实挂载点（内部标记，不参与 JSON 输出）
func prepareDisk(disk Disk, isRoot bool) Disk {
	disk.RealMount = isRoot
	return disk
}

// betterMount 判断新条目是否比已选条目更能代表该文件系统。
func betterMount(cur, prev Disk, curRoot bool) bool {
	// 物理设备优先于 overlay / 虚拟设备：同一块盘的 overlay 容量与底层
	// /dev/vdb 完全相同，展示物理设备才符合用户对“磁盘”的认知。
	if physicalDevice(cur.Device) != physicalDevice(prev.Device) {
		return physicalDevice(cur.Device)
	}
	if curRoot != prev.RealMount {
		return curRoot // 真实挂载点优先于 bind 挂载
	}
	return len(cur.Mount) < len(prev.Mount) // 同级别时取路径更短者（更接近挂载根）
}

// physicalDevice 判断设备名是否指向真实块设备。
func physicalDevice(device string) bool {
	return strings.HasPrefix(device, `/dev/`)
}

// realMountPoints 返回 /proc/mounts 中真实文件系统的挂载点集合
func realMountPoints() map[string]bool {
	roots := make(map[string]bool, 8)
	for _, mount := range listMounts() {
		roots[mount.Mount] = true
	}
	return roots
}

// isMountPoint 判定挂载点是否为目录形态。
//
// 判定顺序：/proc/mounts 已知的真实挂载点直接通过（容器内 bind 挂载的
// 单文件如 /etc/hosts 不在其中，会被过滤）；未知路径回退到文件系统探测，
// 目录视为挂载点、文件与不存在的路径排除（后者多为单文件 bind 挂载）。
func isMountPoint(mount string, roots map[string]bool) bool {
	if strings.Compare(mount, ``) == 0 || !strings.HasPrefix(mount, `/`) {
		return false
	}
	if roots[mount] {
		return true
	}
	return isDir(mount)
}
