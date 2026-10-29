// report.go 体检报告的组装与汇总（排序、计数、结论）。
package systemcheck

import (
	"sort"
)

// levelWeight 排序权重：error 在前，ok 在后。
var levelWeight = map[string]int{
	LevelError:   0,
	LevelWarning: 1,
	LevelInfo:    2,
	LevelOK:      3,
}

// categoryWeight 同级别内按「先看什么」排序：防火墙 → 挂载 → ESP → 容量 → 日志 → 容器 → inode → 系统。
//
// ESP 提到容量前面：分区满了开不了机，比某个数据盘写不进日志更急。
// 日志与容器排在容量之后：它们是「容量被谁吃掉」的下一步归因，先看现象再看原因。
var categoryWeight = map[string]int{
	CategoryFirewall: 0,
	CategoryFstab:    1,
	CategoryBoot:     2,
	CategoryDisk:     3,
	CategoryLog:      4,
	CategoryDocker:   5,
	CategoryInode:    6,
	CategorySystem:   7,
}

// sortItems 排序：级别优先，同级按类别，再按目标稳定排列。
func sortItems(items []*Item) {
	sort.SliceStable(items, func(i, j int) bool {
		li, lj := levelWeight[items[i].Level], levelWeight[items[j].Level]
		if li != lj {
			return li < lj
		}
		ci, cj := categoryWeight[items[i].Category], categoryWeight[items[j].Category]
		if ci != cj {
			return ci < cj
		}
		return items[i].Target < items[j].Target
	})
}

// summarize 汇总计数并得出是否通过。
func summarize(report *Report) {
	report.Error, report.Warning, report.Info = 0, 0, 0
	for _, item := range report.Items {
		switch item.Level {
		case LevelError:
			report.Error++
		case LevelWarning:
			report.Warning++
		case LevelInfo:
			report.Info++
		}
	}
	// 采集不到东西不等于没问题：降级报告一律不算通过，
	// 否则「非 Linux / 关键依赖缺失」会以健康结论收场，比报错更误导。
	report.Healthy = report.Error == 0 && report.Warning == 0 && !report.Unsupported
	// 分值在汇总之后算：它依赖 items 已去重、已填充级别计数
	report.Score = scoreOf(report.Items, report.Unsupported)
}

// dedupe 去掉完全重复的体检项（同一挂载点被不同来源重复判定时可能出现）。
func dedupe(items []*Item) []*Item {
	seen := make(map[string]bool, len(items))
	out := make([]*Item, 0, len(items))
	for _, item := range items {
		key := item.Category + `|` + item.Level + `|` + item.Title
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, item)
	}
	return out
}
