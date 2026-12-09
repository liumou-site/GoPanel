package systemcheck

import (
	"errors"
	"strings"
	"testing"
)

// reportWithScore 构造一份带指定分值的报告（仅用于聚合测试）。
func reportWithScore(score int) *Report {
	report := &Report{Items: []*Item{}, Healthy: score == 100}
	report.Score = &Score{Score: score, Grade: gradeOf(score), Available: true}
	return report
}

func TestAggregateNodesAverageAndMin(t *testing.T) {
	reports := map[string]*Report{
		`a`: reportWithScore(100),
		`b`: reportWithScore(80),
		`c`: reportWithScore(90),
	}
	summary := AggregateNodes([]NodeTarget{
		{Name: `a`}, {Name: `b`}, {Name: `c`},
	}, func(target NodeTarget) (*Report, error) {
		return reports[target.Name], nil
	})
	if summary.Total != 3 || summary.Available != 3 || summary.Failed != 0 {
		t.Fatalf(`统计不符: %+v`, summary)
	}
	if summary.AvgScore != 90 {
		t.Fatalf(`平均分应为 90，实际 %d`, summary.AvgScore)
	}
	if summary.MinScore != 80 || strings.Compare(summary.MinNode, `b`) != 0 {
		t.Fatalf(`最低分应为 b/80，实际 %s/%d`, summary.MinNode, summary.MinScore)
	}
	// 木桶口径：总览等级取最低分节点（80 → 良好），不取平均分的等级
	if strings.Compare(summary.Grade, GradeGood) != 0 {
		t.Fatalf(`总览等级应取最低分等级 good，实际 %s`, summary.Grade)
	}
	// 最该看的排最前
	if strings.Compare(summary.Items[0].Name, `b`) != 0 {
		t.Fatalf(`低分节点应排最前，实际 %s`, summary.Items[0].Name)
	}
}

func TestAggregateNodesFailureIsolated(t *testing.T) {
	summary := AggregateNodes([]NodeTarget{
		{Name: `ok`}, {Name: `down`},
	}, func(target NodeTarget) (*Report, error) {
		if strings.Compare(target.Name, `down`) == 0 {
			return nil, errors.New(`节点不可达`)
		}
		return reportWithScore(95), nil
	})
	if summary.Failed != 1 || summary.Available != 1 {
		t.Fatalf(`失败应被隔离: %+v`, summary)
	}
	// 失败的节点不参与均分
	if summary.AvgScore != 95 {
		t.Fatalf(`失败节点不应稀释均分，实际 %d`, summary.AvgScore)
	}
	// 失败节点排最后，且带原因
	last := summary.Items[len(summary.Items)-1]
	if last.Status || strings.Compare(last.Message, `节点不可达`) != 0 {
		t.Fatalf(`失败节点应排最后并带原因: %+v`, last)
	}
}

func TestAggregateNodesAllFailedUnknownGrade(t *testing.T) {
	summary := AggregateNodes([]NodeTarget{{Name: `a`}}, func(NodeTarget) (*Report, error) {
		return nil, errors.New(`超时`)
	})
	if strings.Compare(summary.Grade, GradeUnknown) != 0 || summary.AvgScore != 0 {
		t.Fatalf(`全部失败不应给出等级: %+v`, summary)
	}
}

func TestAggregateNodesUnavailableScoreCountsZero(t *testing.T) {
	// 采集降级（unsupported）的节点分值不可用，按 0 参与比较——不能因为
	// 「没采到」就当成满分。
	bad := &Report{Items: []*Item{}, Unsupported: true, Score: &Score{Grade: GradeUnknown}}
	summary := AggregateNodes([]NodeTarget{{Name: `bad`}, {Name: `good`}}, func(target NodeTarget) (*Report, error) {
		if strings.Compare(target.Name, `bad`) == 0 {
			return bad, nil
		}
		return reportWithScore(100), nil
	})
	if summary.MinScore != 0 || strings.Compare(summary.MinNode, `bad`) != 0 {
		t.Fatalf(`降级节点应按 0 分计入最低分，实际 %s/%d`, summary.MinNode, summary.MinScore)
	}
}

func TestAggregateNodesEmpty(t *testing.T) {
	summary := AggregateNodes(nil, func(NodeTarget) (*Report, error) { return reportWithScore(100), nil })
	if summary.Total != 0 || strings.Compare(summary.Grade, GradeUnknown) != 0 {
		t.Fatalf(`空目标应给出未知等级: %+v`, summary)
	}
}
