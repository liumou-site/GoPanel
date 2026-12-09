// disk.go 磁盘容量与 inode 用量体检。
//
// 两项分开判定（阈值也不同）：磁盘先满，inode 后满；
// 但 inode 耗尽的症状最迷惑人——df 显示还有空间，写文件却报
// `No space left on device`，所以单独列一类，别和容量混成一条。
package systemcheck

import (
	"fmt"
	"strings"
)

// checkDisk 生成磁盘容量与 inode 体检项。
func checkDisk(p *probe, mounts []mountEntry) []*Item {
	items := make([]*Item, 0, 8)
	seen := map[string]bool{}
	pve := isProxmoxVE(p)
	for _, m := range mounts {
		key := normalizeMount(m.Path)
		if seen[key] || !needsUsageCheck(m, pve) {
			continue
		}
		if _, special := classifySpecial(m); special {
			continue // /boot、ESP 由 checkSpecial 按专用阈值判定，避免两套口径各说一句
		}
		seen[key] = true
		stat, err := p.Statfs(m.Path)
		if err != nil || stat == nil {
			continue // 挂载点已消失 / 权限不足：跳过，不制造噪音
		}
		if stat.Blocks == 0 {
			continue // 文件系统不报告容量（lxcfs、部分存储虚拟挂载）：0/0 判不出任何结论
		}
		items = append(items, capacityItem(m, stat))
		if item := inodeItem(m, stat); item != nil {
			items = append(items, item)
		}
	}
	return items
}

// capacityItem 单挂载点的容量判定。
func capacityItem(m mountEntry, stat *fsStat) *Item {
	blockSize := stat.BlockSize
	u := usage{
		Total: stat.Blocks * blockSize,
		Used:  (stat.Blocks - stat.BlocksFree) * blockSize,
		Free:  stat.BlocksAvail * blockSize,
	}
	pct := percent(u.Used, u.Total)
	detail := fmt.Sprintf(`已用 %s / %s（%.1f%%），可用 %s`, humanBytes(u.Used), humanBytes(u.Total), pct, humanBytes(u.Free))
	level := LevelOK
	advice := ``
	switch {
	case pct >= DiskErrorPercent || (u.Free < DiskMinFreeBytes && pct >= DiskWarnPercent):
		level = LevelError
		advice = `立即清理：日志 / 缓存 / 旧备份优先，或扩容；磁盘写满会导致服务与数据库直接报错`
	case pct >= DiskWarnPercent || u.Free < DiskMinFreeBytes:
		level = LevelWarning
		advice = `容量偏紧，建议清理无用日志与临时文件，或规划扩容`
	}
	title := fmt.Sprintf(`%s 容量使用 %.1f%%`, m.Path, pct)
	if strings.Compare(level, LevelOK) == 0 {
		title = fmt.Sprintf(`%s 容量正常（%.1f%%）`, m.Path, pct)
	}
	return &Item{
		Category: CategoryDisk,
		Level:    level,
		Title:    title,
		Detail:   fmt.Sprintf(`%s（%s）%s`, m.Device, m.FSType, detail),
		Target:   m.Path,
		Advice:   advice,
	}
}

// inodeItem 单挂载点的 inode 判定（文件系统不支持 inode 时返回 nil）。
func inodeItem(m mountEntry, stat *fsStat) *Item {
	if stat.Files == 0 {
		return nil // xfs / btrfs 动态分配 inode，或该 fs 不提供 Files
	}
	pct := percent(stat.Files-stat.FilesFree, stat.Files)
	used := stat.Files - stat.FilesFree
	detail := fmt.Sprintf(`已用 %d / %d 个 inode（%.1f%%），可用 %d 个`, used, stat.Files, pct, stat.FilesFree)
	level := LevelOK
	advice := ``
	switch {
	case pct >= InodeErrorPercent:
		level = LevelError
		advice = `inode 即将耗尽：按目录统计文件数定位海量小文件（find <目录> -xdev -type f 逐层计数）后清理，否则即便有空间也写不进文件`
	case pct >= InodeWarnPercent:
		level = LevelWarning
		advice = `inode 使用偏高，检查是否有大量小文件（邮件队列 / 会话目录 / 缓存碎片）`
	}
	title := fmt.Sprintf(`%s inode 使用 %.1f%%`, m.Path, pct)
	if strings.Compare(level, LevelOK) == 0 {
		title = fmt.Sprintf(`%s inode 正常（%.1f%%）`, m.Path, pct)
	}
	return &Item{
		Category: CategoryInode,
		Level:    level,
		Title:    title,
		Detail:   detail,
		Target:   m.Path,
		Advice:   advice,
	}
}

// needsUsageCheck 该挂载是否需要统计容量（虚拟文件系统不统计）。
//
// pve 为真时跳过 /etc/pve、/var/lib/lxcfs、/var/lib/vz：pmxcfs 只有百来 MiB、
// lxcfs 恒为 0 容量，用数据盘的阈值判永远是「容量偏紧」，纯噪音（见 pve.go）。
func needsUsageCheck(m mountEntry, pve bool) bool {
	if pve && isPVESpecialMount(m) {
		return false
	}
	if pseudoFS[m.FSType] {
		return false
	}
	if !isPseudoDevice(m.Source) {
		return true
	}
	// 源为空但确有目录：可能是 bind 挂载/嵌套目录，容量与父文件系统共享，不重复统计
	return false
}
