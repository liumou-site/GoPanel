//go:build !windows

// disk_mountinfo.go 解析 /proc/self/mountinfo，用于把 overlay 挂载归并到
// 实际承载容量的底层文件系统。
//
// 背景：Docker 为每个运行中的容器建一个 overlay 挂载（路径形如
// /var/lib/docker/overlay2/<id>/merged）。df 会把它们逐条列出，容量等于
// upperdir 所在分区。部分内核为每个 overlay 实例生成独立 f_fsid，仅按
// statfs 的 Fsid 去重无法识别它们其实是同一个分区，导致首页磁盘总量
// 被放大为实际容量 × 挂载次数。通过 mountinfo 的 upperdir/lowerdir
// 反查宿主路径，再对宿主路径 statfs 即可得到底层分区的真实 Fsid。
package sysinfo

import (
	"path"
	"strings"
)

// mountInfoEntry /proc/self/mountinfo 中一条挂载记录的关键字段
type mountInfoEntry struct {
	MountPoint string   // 挂载点（已还原八进制转义）
	FSType     string   // 文件系统类型（如 ext4 / overlay）
	UpperDir   string   // overlay 的 upperdir（已还原转义，非 overlay 为空）
	LowerDirs  []string // overlay 的 lowerdir 列表（已按 : 拆分并还原转义）
}

// parseMountInfo 解析 mountinfo 文本（纯函数，便于单测）。
//
// 行格式：
//
//	mountID parentID major:minor root mountPoint options [optional...] - fstype source superOptions
func parseMountInfo(content string) []mountInfoEntry {
	lines := strings.Split(content, "\n")
	entries := make([]mountInfoEntry, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == `` {
			continue
		}
		left, right, ok := strings.Cut(line, ` - `)
		if !ok {
			continue
		}
		lf := splitFields(left)
		rf := splitFields(right)
		if len(lf) < 5 || len(rf) < 3 {
			continue
		}
		entry := mountInfoEntry{
			MountPoint: unescapeMount(lf[4]),
			FSType:     rf[0],
		}
		if strings.EqualFold(entry.FSType, `overlay`) {
			parseOverlayOptions(rf[2], &entry)
		}
		entries = append(entries, entry)
	}
	return entries
}

// parseOverlayOptions 从 overlay 的 super options 中提取 upperdir / lowerdir。
// 选项以逗号分隔；路径里的逗号、空格在 mountinfo 中是八进制转义，不会误拆。
func parseOverlayOptions(options string, entry *mountInfoEntry) {
	for _, item := range strings.Split(options, `,`) {
		key, value, ok := cut(item, `=`)
		if !ok || strings.Compare(value, ``) == 0 {
			continue
		}
		switch key {
		case `upperdir`:
			entry.UpperDir = unescapeMount(value)
		case `lowerdir`:
			for _, lower := range strings.Split(value, `:`) {
				if strings.Compare(lower, ``) != 0 {
					entry.LowerDirs = append(entry.LowerDirs, unescapeMount(lower))
				}
			}
		}
	}
}

// overlayBackingCandidates 返回 overlay 挂载点对应的底层宿主路径候选。
// upperdir 优先（容器可写层所在分区），其次 lowerdir；找不到返回 nil。
func overlayBackingCandidates(entries []mountInfoEntry, mountPoint string) []string {
	target := cleanMountPath(mountPoint)
	for _, entry := range entries {
		if !strings.EqualFold(entry.FSType, `overlay`) {
			continue
		}
		if strings.Compare(cleanMountPath(entry.MountPoint), target) != 0 {
			continue
		}
		candidates := make([]string, 0, len(entry.LowerDirs)+1)
		if strings.Compare(entry.UpperDir, ``) != 0 {
			candidates = append(candidates, entry.UpperDir)
		}
		candidates = append(candidates, entry.LowerDirs...)
		return candidates
	}
	return nil
}

// readOverlayBackingCandidates 读取当前进程 mountinfo 并返回指定 overlay 挂载点的底层路径候选
func readOverlayBackingCandidates(mountPoint string) []string {
	content := readText(`/proc/self/mountinfo`)
	if strings.Compare(content, ``) == 0 {
		return nil
	}
	return overlayBackingCandidates(parseMountInfo(content), mountPoint)
}

// cleanMountPath 归一化挂载点写法（去掉末尾斜杠与 . 段，根挂载点 / 保持不变）
func cleanMountPath(p string) string {
	if strings.Compare(p, ``) == 0 {
		return ``
	}
	return path.Clean(p)
}
