// fstab.go 挂载持久化体检：当前挂载的「真实磁盘」有没有写进 /etc/fstab。
//
// 检查逻辑（两向比对）：
//   - 正向：已挂载的块设备 / 网络文件系统，fstab 里有没有对应声明 ——
//     没有就是「重启后可能掉」；
//   - 反向：fstab 里声明了、但当前并没有挂上的项 —— 说明挂载失败，
//     常见于设备改名、UUID 写错、挂载点被删。
//
// 不参与判定的：虚拟文件系统（tmpfs/proc 等）、overlay、loop 设备、
// 单文件 bind 挂载（容器里成片出现，与 fstab 无关）、
// PVE 里由 pve-cluster / LXC 托管的特殊目录（/etc/pve 等，见 pve.go）。
package systemcheck

import (
	"fmt"
	"strings"
)

// checkFstab 生成挂载持久化相关的体检项。
func checkFstab(p *probe) []*Item {
	mounts := p.Mounts()
	if len(mounts) == 0 {
		return []*Item{{
			Category: CategoryFstab,
			Level:    LevelInfo,
			Title:    `未能读取当前挂载表`,
			Detail:   `/proc/mounts 不可读，跳过挂载持久化检查`,
		}}
	}
	text, err := p.ReadFile(`/etc/fstab`)
	if err != nil {
		return []*Item{{
			Category: CategoryFstab,
			Level:    LevelWarning,
			Title:    `未找到 /etc/fstab`,
			Detail:   `当前系统没有 /etc/fstab，开机不会自动挂载任何数据盘，数据盘重启后会掉回根分区`,
			Advice:   `为数据盘补充 fstab 条目：/dev/<设备> <挂载点> <文件系统> defaults 0 2`,
		}}
	}
	entries := parseFstab(text)
	if len(entries) == 0 {
		return []*Item{{
			Category: CategoryFstab,
			Level:    LevelWarning,
			Title:    `/etc/fstab 没有任何有效挂载项`,
			Detail:   `文件存在但解析不到挂载声明，开机挂载完全依赖其他机制`,
			Advice:   `为数据盘补充 fstab 条目，写好后用 mount -a 验证不报错再重启`,
		}}
	}

	items := make([]*Item, 0, 8)
	byMount := mountPointSet(entries)
	byDevice := fstabDeviceSet(entries)
	pve := isProxmoxVE(p)

	items = append(items, missedFstabItems(mounts, byMount, byDevice, pve)...)
	items = append(items, failedFstabItems(mounts, entries)...)
	if len(items) == 0 {
		items = append(items, &Item{
			Category: CategoryFstab,
			Level:    LevelOK,
			Title:    `挂载配置与 /etc/fstab 一致`,
			Detail:   fmt.Sprintf(`%d 个持久化挂载点均已在 fstab 中声明，无失效条目`, countDiskMounts(mounts, pve)),
			Target:   `/etc/fstab`,
		})
	}
	return items
}

// missedFstabItems 已挂载但未写入 fstab 的项。pve 为真时跳过 PVE 托管的特殊挂载。
func missedFstabItems(mounts []mountEntry, byMount map[string]*fstabEntry, byDevice map[string]*fstabEntry, pve bool) []*Item {
	items := make([]*Item, 0, 4)
	seen := map[string]bool{}
	for _, m := range mounts {
		if !needsPersist(m, pve) || seen[m.Path] {
			continue
		}
		seen[m.Path] = true
		if byMount[normalizeMount(m.Path)] != nil {
			continue
		}
		if _, ok := byDevice[normalizeDevice(m.Source)]; ok {
			continue // 设备写法对上即可，挂载点写法差异不算漏配
		}
		if _, ok := byDevice[normalizeDevice(m.Device)]; ok {
			continue
		}
		level, advice := levelForMount(m)
		items = append(items, &Item{
			Category: CategoryFstab,
			Level:    level,
			Title:    fmt.Sprintf(`%s 未写入 /etc/fstab`, m.Path),
			Detail:   fmt.Sprintf(`当前由 %s（%s）挂载，fstab 中没有对应条目，重启后可能不会自动挂上`, m.Device, m.FSType),
			Target:   m.Path,
			Advice:   advice,
		})
	}
	return items
}

// failedFstabItems fstab 声明了但当前未挂载的项。
func failedFstabItems(mounts []mountEntry, entries []*fstabEntry) []*Item {
	mounted := make(map[string]bool, len(mounts))
	for _, m := range mounts {
		mounted[normalizeMount(m.Path)] = true
	}
	items := make([]*Item, 0, 4)
	for _, entry := range entries {
		if isIgnoredFstabType(entry.FSType) || strings.EqualFold(entry.Options, `noauto`) {
			continue
		}
		if strings.Contains(entry.Options, `noauto`) {
			continue // 显式声明不自动挂载，属用户预期
		}
		if mounted[normalizeMount(entry.Mount)] {
			continue
		}
		items = append(items, &Item{
			Category: CategoryFstab,
			Level:    LevelWarning,
			Title:    fmt.Sprintf(`fstab 条目 %s 当前未挂载`, entry.Mount),
			Detail:   fmt.Sprintf(`/etc/fstab 第 %d 行声明 %s → %s（%s），但当前挂载表中不存在该挂载点`, entry.Line, entry.Spec, entry.Mount, entry.FSType),
			Target:   entry.Mount,
			Advice:   `确认设备是否存在（blkid / lsblk）、挂载点目录是否被删，修正后执行 mount -a 验证`,
		})
	}
	return items
}

// needsPersist 该挂载是否属于「本该写进 fstab」的对象。
//
// pve 为真时，/etc/pve、/var/lib/lxcfs、/var/lib/vz 这类由集群服务托管的挂载点直接
// 返回 false：它们是服务开机自挂载的虚拟文件系统，写进 fstab 不生效还可能拖垮开机。
func needsPersist(m mountEntry, pve bool) bool {
	if isPseudoDevice(m.Source) || isPseudoDevice(m.Device) {
		return false
	}
	if pseudoFS[m.FSType] {
		return false
	}
	if pve && isPVEServiceMount(m) {
		return false
	}
	if networkFS[m.FSType] {
		return true // 网络挂载同样有持久化意义，按 info 提示
	}
	return strings.HasPrefix(m.Device, `/dev/`) || strings.HasPrefix(m.Source, `UUID=`) ||
		strings.HasPrefix(m.Source, `LABEL=`) || strings.HasPrefix(m.Source, `/dev/`)
}

// levelForMount 本地磁盘漏配判 warning，网络 / 特殊挂载判 info。
func levelForMount(m mountEntry) (string, string) {
	if networkFS[m.FSType] {
		return LevelInfo, `如需开机自动挂载，请补充 fstab 条目（网络存储还需 _netdev 与网络就绪依赖）`
	}
	return LevelWarning, fmt.Sprintf(`补充 fstab 条目：%s %s %s defaults 0 2（建议用 UUID= 写法避免设备名漂移）`, m.Device, m.Path, m.FSType)
}

// isIgnoredFstabType 判断 fstab 项是否本就不该参与「未挂载」告警。
func isIgnoredFstabType(fsType string) bool {
	return pseudoFS[fsType] || strings.Compare(fsType, `swap`) == 0
}

// countDiskMounts 统计需要持久化的挂载点数量（用于 OK 文案）。
func countDiskMounts(mounts []mountEntry, pve bool) int {
	n := 0
	seen := map[string]bool{}
	for _, m := range mounts {
		if needsPersist(m, pve) && !seen[m.Path] {
			seen[m.Path] = true
			n++
		}
	}
	return n
}
