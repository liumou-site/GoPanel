// special.go 启动链路上的特殊分区体检（/boot、/boot/efi 等）。
//
// 为什么不和普通数据盘同一套阈值：
//   - 这些分区天生很小（EFI 分区 ESP 一般 100~512 MiB，/boot 也就 500 MiB~1 GiB），
//     「剩余不足 1 GiB 就提醒」在它们身上等于永远提醒，提醒一多整页就没人看了；
//   - 它们的容量参考值不是绝对值而是「能否放下一份完整内容」：ESP 常常被
//     fwupd 的历史固件残留（每份 10~100 MiB）塞满，一旦塞满固件更新直接失败；
//     /boot 则要装得下至少一份新内核 + initramfs；
//   - 它们坏了不是「服务写不进日志」而是「开不了机 / 修不了内核」，所以判 error 更早。
//
// 设计取舍：ESP 单独成类（CategoryBoot），因为它的处理动作和 /boot 不同
// （清 fwupd 固件残留 vs 清旧内核），前端也需要能按类别一眼筛出来；
// /boot 仍归入 disk 类，只是换一套阈值与建议。
package systemcheck

import (
	"fmt"
	"strings"
)

// 特殊分区阈值。
//
// 百分比比普通盘更早提醒（75/90 vs 80/90）：这些分区本身不会有「正常增长」，
// 涨到 75% 通常是残留没清。绝对余量则比普通盘(1 GiB)小得多——512 MiB 的 ESP
// 剩 8 MiB 已经等于废了，但永远到不了 1 GiB。
const (
	SpecialWarnPercent      = 75.0      // 特殊分区容量提醒线
	SpecialErrorPercent     = 90.0      // 特殊分区容量故障线
	ESPReserveWarnBytes     = 8 << 20   // ESP 剩余不足 8 MiB：固件/内核更新会直接失败
	BootReserveWarnBytes    = 8 << 20   // /boot 剩余不足 8 MiB：装不下新内核
	BootExpectedKernelBytes = 128 << 20 // 一份新内核 + initramfs 的保守估计
)

// vfatFS ESP 可能的文件系统写法（内核 / 用户态工具混用）。
var vfatFS = map[string]bool{`vfat`: true, `efi`: true, `fat`: true, `msdos`: true, `fat32`: true}

// specialPartition 一个被识别的启动链路分区。
type specialPartition struct {
	Mount  string // 挂载点（已归一化）
	FSType string
	Kind   string // boot / efi
}

// specialSpec 特殊分区的判定规则。
type specialSpec struct {
	Label        string // 展示名：/boot / ESP
	Category     string // 归属类别：ESP 单独一类，/boot 仍属 disk
	ReserveBytes uint64 // 剩余低于此值即提醒
	NeedKernel   bool   // 是否按「装得下一份内核」判定
}

// classifySpecial 判断挂载点是否属于启动链路上的特殊分区。
//
// 认两种：
//   - /boot 本身（含 /boot 用单独分区的常见布局）；
//   - ESP：/boot/efi、/efi、/boot/EFI（大小写不敏感），或文件系统是 vfat 且
//     挂载点在 /boot 之下（arch / 部分发行版把 ESP 直接挂在 /boot）。
//
// 根分区、/data 这类普通分区返回 false，走通用阈值。
func classifySpecial(m mountEntry) (specialPartition, bool) {
	mount := normalizeMount(m.Path)
	lower := strings.ToLower(mount)
	if isESPMount(lower, m.FSType) {
		return specialPartition{Mount: mount, FSType: m.FSType, Kind: `efi`}, true
	}
	if strings.Compare(lower, `/boot`) == 0 {
		return specialPartition{Mount: mount, FSType: m.FSType, Kind: `boot`}, true
	}
	return specialPartition{}, false
}

// isESPMount 是否为 EFI 系统分区。
func isESPMount(lowerMount, fsType string) bool {
	switch lowerMount {
	case `/boot/efi`, `/efi`:
		return true
	}
	// vfat 出现在 /boot 或其子目录：arch 等发行版把 ESP 直接当 /boot 用，
	// 扩容 / 清理动作与 ESP 一致（清固件残留、注意权限），按 ESP 处理。
	if vfatFS[strings.ToLower(fsType)] && (strings.Compare(lowerMount, `/boot`) == 0 || strings.HasPrefix(lowerMount, `/boot/`)) {
		return true
	}
	return false
}

// specFor 取该分区的判定规则。
func specFor(part specialPartition) specialSpec {
	if strings.Compare(part.Kind, `efi`) == 0 {
		return specialSpec{
			Label:        `ESP`,
			Category:     CategoryBoot,
			ReserveBytes: ESPReserveWarnBytes,
			NeedKernel:   false,
		}
	}
	return specialSpec{
		Label:        `/boot`,
		Category:     CategoryDisk,
		ReserveBytes: BootReserveWarnBytes,
		NeedKernel:   true,
	}
}

// checkSpecial 生成特殊分区体检项（容量 + 挂载选项 + ESP 关键项）。
//
// 普通挂载点的容量判定在 disk.go，这里只处理被 classifySpecial 认出的分区，
// 返回的项会替换掉该挂载点在通用容量判定里的结论（见 checkDisk）。
func checkSpecial(p *probe) []*Item {
	mounts := p.Mounts()
	entries := readFstabEntries(p)
	items := make([]*Item, 0, 6)
	seen := map[string]bool{}
	for _, m := range mounts {
		part, ok := classifySpecial(m)
		if !ok || seen[part.Mount] {
			continue
		}
		seen[part.Mount] = true
		stat, err := p.Statfs(m.Path)
		if err != nil || stat == nil {
			continue // 挂载点读不到（权限 / 已卸载）：不制造噪音
		}
		spec := specFor(part)
		items = append(items, specialCapacityItem(m, part, spec, stat))
		items = append(items, specialOptionItems(m, part, entries)...)
	}
	items = append(items, espKeyItems(p, mounts)...)
	return items
}

// specialCapacityItem 特殊分区的容量判定。
func specialCapacityItem(m mountEntry, part specialPartition, spec specialSpec, stat *fsStat) *Item {
	u := usage{
		Total: stat.Blocks * stat.BlockSize,
		Used:  (stat.Blocks - stat.BlocksFree) * stat.BlockSize,
		Free:  stat.BlocksAvail * stat.BlockSize,
	}
	pct := percent(u.Used, u.Total)
	detail := fmt.Sprintf(`%s（%s，%s）已用 %s / %s（%.1f%%），可用 %s`,
		m.Device, m.FSType, spec.Label, humanBytes(u.Used), humanBytes(u.Total), pct, humanBytes(u.Free))

	level := LevelOK
	advice := ``
	switch {
	case pct >= SpecialErrorPercent:
		level = LevelError
		advice = specOverflowAdvice(part, true)
	case pct >= SpecialWarnPercent || u.Free < spec.ReserveBytes:
		level = LevelWarning
		advice = specOverflowAdvice(part, false)
	case spec.NeedKernel && u.Free < BootExpectedKernelBytes:
		// 空间没到提醒线，但已经装不下一份新内核：先提示，别等到升级内核时才炸
		level = LevelInfo
		advice = `剩余空间勉强够用，建议清理旧内核（保留 2 个即可），否则下次内核升级可能失败`
	}

	label := part.Mount // 标题写真实挂载点：一台机器可能同时有 /boot 与 /boot/efi
	title := fmt.Sprintf(`%s 容量使用 %.1f%%`, label, pct)
	if strings.Compare(level, LevelOK) == 0 {
		title = fmt.Sprintf(`%s 容量正常（%.1f%%）`, label, pct)
	}
	return &Item{
		Category: spec.Category,
		Level:    level,
		Title:    title,
		Detail:   detail,
		Target:   part.Mount,
		Advice:   advice,
	}
}

// specOverflowAdvice 特殊分区容量告警的处理建议（按分区类型给可执行动作）。
func specOverflowAdvice(part specialPartition, severe bool) string {
	severity := `空间偏紧`
	if severe {
		severity = `空间即将耗尽`
	}
	if strings.Compare(part.Kind, `efi`) == 0 {
		return severity + `：先删 fwupd 历史固件残留（/boot/efi/EFI/*/*.cap 与 fwupd-* 目录）与旧 efi 备份；ESP 满会导致内核更新与固件更新直接失败`
	}
	return severity + `：清理旧内核（保留 2 个版本）与残留 initramfs；/boot 满会导致内核升级失败、机器下次重启起不来`
}

// specialOptionItems 特殊分区的挂载选项核对（挂载失败最常见的两个原因）。
func specialOptionItems(m mountEntry, part specialPartition, entries []*fstabEntry) []*Item {
	spec := specFor(part)
	entry := findFstabEntry(entries, part.Mount, m)
	if entry == nil {
		return nil // 漏配 fstab 由 checkFstab 报，不在这里重复
	}
	options := parseOptions(entry.Options)
	items := make([]*Item, 0, 1)
	if strings.Compare(part.Kind, `efi`) == 0 {
		if !options[`umask`] && !options[`fmask`] {
			items = append(items, &Item{
				Category: CategoryBoot,
				Level:    LevelWarning,
				Title:    `ESP 挂载未限制访问权限（缺 umask=0077）`,
				Detail:   fmt.Sprintf(`/etc/fstab 第 %d 行 %s 的挂载选项为「%s」，没有 umask/fmask，普通用户可读写 ESP`, entry.Line, part.Mount, optionText(entry.Options)),
				Target:   part.Mount,
				Advice:   `改为 umask=0077（或 fmask=0077,dmask=0077），避免非特权用户替换 /boot/efi 下的引导程序`,
			})
		}
		return items
	}
	if options[`noexec`] {
		items = append(items, &Item{
			Category: spec.Category,
			Level:    LevelWarning,
			Title:    fmt.Sprintf(`%s 以 noexec 挂载，内核升级可能失败`, part.Mount),
			Detail:   fmt.Sprintf(`/etc/fstab 第 %d 行：%s`, entry.Line, entry.Options),
			Target:   part.Mount,
			Advice:   `去掉 noexec（部分发行版的内核安装脚本需要执行 /boot 下的辅助文件）`,
		})
	}
	return items
}
