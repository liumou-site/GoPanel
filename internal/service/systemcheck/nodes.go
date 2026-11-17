// nodes.go 多节点体检聚合：主节点侧并发拉取各受管节点（含本机）的体检结论。
//
// 为什么聚合落在主节点而不是让前端并行拉：节点清单、节点令牌、直连/隧道兜底
// 这些只有主节点知道；前端逐节点拉会把「哪台能连、哪台超时」的判定散到浏览器里，
// 且切节点视角一变数字就跳。这里一次性给出「本机 + 全部受管节点」的横向结果。
//
// 两条硬约束：
//   - **逐节点失败不拖垮整体**：某台节点离线 / 令牌失效只让那一行带 error，
//     其余照常返回。多点部署里总有机器不通，一次全红等于没有信息；
//   - **不重复造采集**：节点侧就是跑同一份 GoPanel，体检走它自己的
//     /api/agent/system/check，判定口径天然一致，主节点不重算分数。
package systemcheck

import (
	"sort"
	"sync"
	"time"
)

// NodeKind 体检来源类型。
const (
	NodeKindLocal = `local` // 本机（运行主节点的这台机器）
	NodeKindNode  = `node`  // 受管节点（子节点）
)

// NodeCheck 一个节点的体检结果（主节点视角）。
type NodeCheck struct {
	Uuid string `json:"uuid"` // 节点 UUID（本机为空）
	Name string `json:"name"` // 节点名（本机为「本机」）
	Kind string `json:"kind"` // local / node
	// Status 采集是否成功：失败时 Report 为 nil，Message 说明原因。
	Status  bool   `json:"status"`
	Message string `json:"message"`
	// Report 该节点的完整体检报告（含分值），失败时为 nil。
	Report *Report `json:"report"`
}

// NodeSummary 多节点体检总览。
type NodeSummary struct {
	Items []*NodeCheck `json:"items"` // 各节点结果（按分值从低到高，最该看的排前面）
	Total int          `json:"total"` // 参与体检的节点数（含本机）
	// Failed 采集失败的节点数（离线 / 不可达），这些节点不参与均分
	Failed    int `json:"failed"`
	Available int `json:"available"` // 成功采集的节点数
	// AvgScore 成功采集节点的平均分（四舍五入）；无成功节点时为 0。
	// ⚠️ 是**平均**不是加权：每台机器同等重要，一台不及格不该被九台满分稀释掉。
	AvgScore int `json:"avg_score"`
	// MinScore / MinNode 最低分与其节点名（首页卡片直接展示「最差的那台」）
	MinScore int    `json:"min_score"`
	MinNode  string `json:"min_node"`
	// Grade 总览等级：取最低分节点的等级（木桶口径，不取平均分的等级）
	Grade string `json:"grade"`
	// CollectedAt 本轮体检完成时间（Unix 秒，0=未知）。
	// 首页默认展示上一次的体检快照，卡片据此显示「体检完成时间」，
	// 用户不必每次进首页都触发一轮采集。
	CollectedAt int64 `json:"collected_at"`
}

// NodeTarget 一个待采集的节点（由调用方给出，本包不依赖 hostnode 域）。
type NodeTarget struct {
	Uuid string // 节点 UUID（本机为空）
	Name string // 展示名
	Kind string // local / node
}

// NodeFetchFunc 单节点体检采集函数（返回该节点报告；错误即失败原因）。
type NodeFetchFunc func(target NodeTarget) (*Report, error)

// nodeConcurrency 并发采集上限。
//
// 与升级批量检查同量级（8）：每台节点的体检会 statfs 全部挂载点，
// 节点多时全量并发既打满出口也让对端短暂变慢，串行又白等一轮超时。
const nodeConcurrency = 8

// AggregateNodes 并发采集各节点体检并聚合总览。
//
// 本机由调用方以 NodeKindLocal 放进 targets；本包不自己判断「谁是本机」，
// 那是装配层的事（见 handler/systemcheck）。
func AggregateNodes(targets []NodeTarget, fetch NodeFetchFunc) *NodeSummary {
	out := &NodeSummary{Items: make([]*NodeCheck, 0, len(targets)), Total: len(targets)}
	if len(targets) == 0 {
		out.Grade = GradeUnknown
		return out
	}
	results := make([]*NodeCheck, len(targets))
	sem := make(chan struct{}, nodeConcurrency)
	var wg sync.WaitGroup
	for i, target := range targets {
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, t NodeTarget) {
			defer wg.Done()
			defer func() { <-sem }()
			results[idx] = fetchOne(t, fetch)
		}(i, target)
	}
	wg.Wait()
	out.Items = results
	summarizeNodes(out)
	out.CollectedAt = time.Now().Unix()
	return out
}

// fetchOne 采集单个节点（失败只记该节点，不向上抛）。
func fetchOne(target NodeTarget, fetch NodeFetchFunc) *NodeCheck {
	check := &NodeCheck{Uuid: target.Uuid, Name: target.Name, Kind: target.Kind}
	report, err := fetch(target)
	if err != nil {
		check.Message = err.Error()
		return check
	}
	check.Status = true
	check.Report = report
	return check
}

// summarizeNodes 汇总总览统计量并排序。
func summarizeNodes(out *NodeSummary) {
	sum, min, minName := 0, -1, ``
	for _, item := range out.Items {
		if !item.Status {
			out.Failed++
			continue
		}
		out.Available++
		score := nodeScore(item)
		sum += score
		if min < 0 || score < min {
			min, minName = score, item.Name
		}
	}
	if out.Available > 0 {
		out.AvgScore = (sum + out.Available/2) / out.Available
		out.MinScore, out.MinNode = min, minName
		out.Grade = gradeOf(min)
	} else {
		// 一台都没采到：不给等级，避免「全离线」显示成「优秀」
		out.Grade = GradeUnknown
	}
	sortNodes(out.Items)
}

// nodeScore 取节点分值（不可用时按 0 计，与「采不到不等于没问题」同口径）。
func nodeScore(item *NodeCheck) int {
	if item.Report == nil || item.Report.Score == nil || !item.Report.Score.Available {
		return 0
	}
	return item.Report.Score.Score
}

// sortNodes 排序：采集失败的排最后，其余按分值从低到高（最该看的在前）。
func sortNodes(items []*NodeCheck) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Status != items[j].Status {
			return items[i].Status // 成功采集的排在失败的前面
		}
		if !items[i].Status {
			return items[i].Name < items[j].Name
		}
		return nodeScore(items[i]) < nodeScore(items[j])
	})
}
