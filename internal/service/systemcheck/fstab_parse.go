// fstab_parse.go /etc/fstab 解析：把「文件写的是什么」变成「声明了哪些挂载」。
//
// 只做语法层面的抽取，不做正确性判断（那在 fstab.go 里）。
// 注意 fstab 的坑：字段用空白分隔、`#` 开头为注释、行内不支持行尾注释，
// 路径里的空格以八进制转义（\040）表示。
package systemcheck

import (
	"strings"
)

// fstabEntry /etc/fstab 中的一条挂载声明。
type fstabEntry struct {
	Spec    string // 第 1 列：设备 / UUID= / LABEL= / 远程路径
	Mount   string // 第 2 列：挂载点
	FSType  string // 第 3 列：文件系统类型
	Options string // 第 4 列：挂载选项
	Dump    string // 第 5 列：dump 备份
	Pass    string // 第 6 列：fsck 顺序
	Line    int    // 行号（报问题时指路）
}

// parseFstab 解析 fstab 文本，忽略空行与注释行。
//
// 字段不足 3 列的行走不通，直接跳过——真实机器上出现过被截断的 fstab，
// 报出来也没法修，交给「fstab 语法」这类问题由系统自己 mount 时暴露。
func parseFstab(text string) []*fstabEntry {
	entries := make([]*fstabEntry, 0, 8)
	for idx, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if strings.Compare(line, ``) == 0 || strings.HasPrefix(line, `#`) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		entry := &fstabEntry{
			Spec:   unescapeMount(fields[0]),
			Mount:  unescapeMount(fields[1]),
			FSType: fields[2],
			Line:   idx + 1,
		}
		if len(fields) > 3 {
			entry.Options = fields[3]
		}
		if len(fields) > 4 {
			entry.Dump = fields[4]
		}
		if len(fields) > 5 {
			entry.Pass = fields[5]
		}
		entries = append(entries, entry)
	}
	return entries
}

// mountPointSet 取出 fstab 中声明的挂载点集合（统一去掉末尾斜杠）。
func mountPointSet(entries []*fstabEntry) map[string]*fstabEntry {
	set := make(map[string]*fstabEntry, len(entries))
	for _, entry := range entries {
		set[normalizeMount(entry.Mount)] = entry
	}
	return set
}

// normalizeMount 统一挂载点写法：去掉末尾斜杠（根挂载点 `/` 保留），
// 并折叠重复斜杠，避免 /data 与 /data/ 被判成两个不同挂载点。
func normalizeMount(path string) string {
	p := strings.TrimSpace(path)
	if strings.Compare(p, ``) == 0 {
		return p
	}
	for strings.Contains(p, `//`) {
		p = strings.ReplaceAll(p, `//`, `/`)
	}
	if len(p) > 1 {
		p = strings.TrimRight(p, `/`)
		if strings.Compare(p, ``) == 0 {
			return `/`
		}
	}
	return p
}

// fstabDeviceSet 取出 fstab 中声明的设备写法集合（归一化后）。
func fstabDeviceSet(entries []*fstabEntry) map[string]*fstabEntry {
	set := make(map[string]*fstabEntry, len(entries))
	for _, entry := range entries {
		set[normalizeDevice(entry.Spec)] = entry
	}
	return set
}
