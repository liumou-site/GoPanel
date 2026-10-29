// score.go 体检分值体系：把分级结论折算成 0~100 的总体得分。
//
// 为什么不只用「有没有问题」：Healthy 是二值结论，接管一台机器时看不出
// 「只是提示」和「随时会炸」的差别，也无法在多台机器之间排序。分值给出一个
// 可比较、可设阈值的量化口径，首页卡片与多节点总览都靠它。
//
// 三条设计约束：
//   - **扣分制**：满分 100，按体检项逐条扣；没有「加分项」，取值有上界与下界；
//   - **同类封顶**：同一类别（如 20 个挂载点都超 80%）最多扣到该类上限。
//     否则挂载点多的机器天生低分，分值比的是挂载点数量而不是健康状况；
//   - **无法确认不等于满分**：采集降级（非 Linux）直接判 0 分并标记不可用，
//     与 Healthy 的口径一致——报个好看的分数比报错更误导人。
package systemcheck

import "math"

// LevelPenalty 各级别单条扣分（同类别内累加，受 CategoryCap 封顶）。
var LevelPenalty = map[string]int{
	LevelError:   12,
	LevelWarning: 5,
	LevelInfo:    1,
	LevelOK:      0,
}

// CategoryCap 各类别扣分上限（防止同一类问题刷屏式扣分）。
var CategoryCap = map[string]int{
	CategoryFirewall: 30, // 防火墙没开是单项最严重的问题，但也就扣到这里
	CategoryFstab:    25, // 挂载点多且都漏配时仍不该跌破及格线以下太多
	CategoryBoot:     30, // 开不了机的第一现场，给足权重
	CategoryDisk:     25,
	CategoryInode:    15,
	CategoryLog:      20, // 日志打满系统分区是高频事故，但它本身可清理，权重低于开不了机
	CategoryDocker:   20, // 数据目录落系统盘属于「迟早会炸」，与日志同类
	CategorySystem:   15, // 常见隐患多为提示性质（swap / 时间同步），扣分不宜重
}

// defaultCategoryCap 未登记类别的扣分上限（新增类别忘了登记时仍受约束）。
const defaultCategoryCap = 20

// 等级阈值（分数从高到低匹配）。
const (
	GradeExcellentMin = 90 // 90 分以上：优秀
	GradeGoodMin      = 75 // 75 分以上：良好
	GradePassMin      = 60 // 60 分以上：及格
)

// 等级取值（前端按等级着色，不自己算分数区间）。
const (
	GradeExcellent = `excellent` // 优秀：无 error 且顶多零星提示
	GradeGood      = `good`      // 良好：有建议处理项，但不紧急
	GradePass      = `pass`      // 及格：存在必须处理项，需尽快安排
	GradeFail      = `fail`      // 不及格：问题集中在关键类别
	GradeUnknown   = `unknown`   // 未知：采集降级，无法给出分值
)

// Dimension 一个体检类别的分值明细（首页与体检页据此展示「分数丢在哪」）。
type Dimension struct {
	Category string `json:"category"` // 类别：fstab / firewall / disk / inode / boot / log / docker / system
	Score    int    `json:"score"`    // 该类别得分（100 - 本类扣分）
	Penalty  int    `json:"penalty"`  // 该类别累计扣分（已封顶）
	Error    int    `json:"error"`    // 本类必须处理条数
	Warning  int    `json:"warning"`  // 本类建议处理条数
	Info     int    `json:"info"`     // 本类提示条数
	Capped   bool   `json:"capped"`   // 本类是否已触及扣分上限（再看更多同类项不会再降分）
}

// Score 体检总分（0~100）。
//
// 语义边界：Unsupported 时 Score=0 / Available=false / Grade=unknown——
// 「采不到」与「满分」绝不可混淆。
type Score struct {
	Score       int          `json:"score"`       // 总分 0~100
	Grade       string       `json:"grade"`       // 等级：excellent / good / pass / fail / unknown
	Available   bool         `json:"available"`   // 分值是否可用（采集降级时为 false）
	Deduction   int          `json:"deduction"`   // 总扣分（= 100 - Score，Available 时成立）
	Dimensions  []*Dimension `json:"dimensions"`  // 各维度明细（按扣分从多到少排序）
	Unsupported bool         `json:"unsupported"` // 采集降级：分值不可用
}

// scoreOf 由体检项计算分值。
func scoreOf(items []*Item, unsupported bool) *Score {
	out := &Score{Dimensions: make([]*Dimension, 0, len(CategoryCap))}
	if unsupported {
		out.Grade = GradeUnknown
		out.Unsupported = true
		return out
	}
	byCategory := make(map[string]*Dimension, len(CategoryCap))
	for _, item := range items {
		dim := byCategory[item.Category]
		if dim == nil {
			dim = &Dimension{Category: item.Category}
			byCategory[item.Category] = dim
		}
		switch item.Level {
		case LevelError:
			dim.Error++
		case LevelWarning:
			dim.Warning++
		case LevelInfo:
			dim.Info++
		}
	}
	total := 0
	for _, dim := range byCategory {
		raw := 0
		if dim.Error > 0 {
			raw += dim.Error * LevelPenalty[LevelError]
		}
		if dim.Warning > 0 {
			raw += dim.Warning * LevelPenalty[LevelWarning]
		}
		if dim.Info > 0 {
			raw += dim.Info * LevelPenalty[LevelInfo]
		}
		capped := categoryCap(dim.Category)
		dim.Penalty = raw
		if dim.Penalty > capped {
			dim.Penalty = capped
			dim.Capped = true
		}
		dim.Score = 100 - dim.Penalty
		total += dim.Penalty
		out.Dimensions = append(out.Dimensions, dim)
	}
	total = clampScore(total)
	out.Available = true
	out.Deduction = total
	out.Score = 100 - total
	out.Grade = gradeOf(out.Score)
	sortDimensions(out.Dimensions)
	return out
}

// categoryCap 取类别扣分上限（未登记给默认值）。
func categoryCap(category string) int {
	if cap, ok := CategoryCap[category]; ok {
		return cap
	}
	return defaultCategoryCap
}

// clampScore 把扣分夹在 [0,100]（负数或溢出不该产出 100+ 的分值）。
func clampScore(n int) int {
	return int(math.Max(0, math.Min(100, float64(n))))
}

// gradeOf 分数 → 等级。
func gradeOf(score int) string {
	switch {
	case score >= GradeExcellentMin:
		return GradeExcellent
	case score >= GradeGoodMin:
		return GradeGood
	case score >= GradePassMin:
		return GradePass
	default:
		return GradeFail
	}
}

// sortDimensions 维度排序：扣分多的在前（用户先看丢分最多的那类），
// 同扣分按类别权重（与体检项排序同源，避免两处口径不一致）。
func sortDimensions(dims []*Dimension) {
	sortSlice(dims, func(i, j int) bool {
		if dims[i].Penalty != dims[j].Penalty {
			return dims[i].Penalty > dims[j].Penalty
		}
		return categoryWeight[dims[i].Category] < categoryWeight[dims[j].Category]
	})
}
