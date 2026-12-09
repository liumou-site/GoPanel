// special_esp.go ESP 内容检查：引导目录在不在。
//
// 单独一个文件是因为它读的是 ESP 里的目录结构，而不是容量 / 挂载选项——
// 出问题要看的证据完全不同（efibootmgr 而不是 df）。
package systemcheck

import (
	"fmt"
	"sort"
	"strings"
)

// espKeyItems ESP 关键内容检查：引导目录在不在。
//
// 只看「有没有 EFI 引导程序」，不判断 sign-required / dbx 这类安全启动细节——
// 那些要读 efivars 且高度依赖发行版，误报代价比漏报大。
func espKeyItems(p *probe, mounts []mountEntry) []*Item {
	items := make([]*Item, 0, 2)
	for _, m := range mounts {
		part, ok := classifySpecial(m)
		if !ok || strings.Compare(part.Kind, `efi`) != 0 {
			continue
		}
		dir, err := p.ReadDir(m.Path + `/EFI`)
		if err != nil {
			// ESP 存在但没有 EFI 目录：可能是刚格式化的空分区，也可能是引导程序装在别处。
			// 先提示不下结论，避免对 chroot / 双系统环境误判成故障。
			items = append(items, &Item{
				Category: CategoryBoot,
				Level:    LevelInfo,
				Title:    fmt.Sprintf(`%s 下未找到 EFI 引导目录`, part.Mount),
				Detail:   fmt.Sprintf(`%s/EFI 不可读或不存在，若本机以 UEFI 启动，引导程序应在该目录下`, part.Mount),
				Target:   part.Mount,
				Advice:   `确认引导方式（UEFI / Legacy）：UEFI 启动时用 efibootmgr -v 核对，必要时重装引导（grub-install --target=x86_64-efi 或发行版对应命令）`,
			})
			continue
		}
		sort.Strings(dir)
		items = append(items, &Item{
			Category: CategoryBoot,
			Level:    LevelOK,
			Title:    fmt.Sprintf(`%s 引导目录正常`, part.Mount),
			Detail:   fmt.Sprintf(`%s/EFI 下存在 %d 个引导项：%s`, part.Mount, len(dir), strings.Join(dir, `、`)),
			Target:   part.Mount,
		})
	}
	return items
}

// readFstabEntries 读并解析 fstab（不可读时返回空，特殊分区判定降级为「不核对选项」）。
func readFstabEntries(p *probe) []*fstabEntry {
	text, err := p.ReadFile(`/etc/fstab`)
	if err != nil {
		return nil
	}
	return parseFstab(text)
}

// findFstabEntry 找到与该挂载点对应的 fstab 条目（挂载点优先，其次设备）。
func findFstabEntry(entries []*fstabEntry, mount string, m mountEntry) *fstabEntry {
	key := normalizeMount(mount)
	for _, entry := range entries {
		if strings.Compare(normalizeMount(entry.Mount), key) == 0 {
			return entry
		}
	}
	devices := map[string]bool{normalizeDevice(m.Device): true, normalizeDevice(m.Source): true}
	for _, entry := range entries {
		if devices[normalizeDevice(entry.Spec)] {
			return entry
		}
	}
	return nil
}

// parseOptions 把挂载选项拆成集合。
//
// 键值对（umask=0077）只保留键——判「有没有限制权限」看的是键，
// 具体值对了错了一样都得改，没必要在这里逼用户看数值。
func parseOptions(raw string) map[string]bool {
	options := make(map[string]bool, 6)
	for _, field := range strings.Split(raw, `,`) {
		field = strings.TrimSpace(field)
		if strings.Compare(field, ``) == 0 {
			continue
		}
		if idx := strings.IndexByte(field, '='); idx > 0 {
			options[strings.ToLower(field[:idx])] = true
			continue
		}
		options[strings.ToLower(field)] = true
	}
	return options
}

// optionText fstab 第 4 列为空时给出可读占位（空字符串在报告里看不出含义）。
func optionText(raw string) string {
	raw = strings.TrimSpace(raw)
	if strings.Compare(raw, ``) == 0 {
		return `defaults（按内核默认）`
	}
	return raw
}
