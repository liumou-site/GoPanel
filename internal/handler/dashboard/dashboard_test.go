package dashboard

import (
	"strings"
	"testing"

	systemchecksvc "cnb.cool/liumou178/GoPanel/internal/service/systemcheck"
)

func TestCheckSummaryOf(t *testing.T) {
	overview := &systemchecksvc.NodeSummary{
		Total: 3, Failed: 1, MinScore: 60, MinNode: "node-b", AvgScore: 80,
		Grade: "good", Available: 2,
		Items: []*systemchecksvc.NodeCheck{
			{Status: true, Report: &systemchecksvc.Report{Error: 2, Warning: 3}},
			{Status: false, Report: &systemchecksvc.Report{Error: 99, Warning: 99}}, // 失败项不计
			{Status: true, Report: nil}, // 无报告不计
			{Status: true, Report: &systemchecksvc.Report{Error: 1, Warning: 4}},
		},
	}
	got := checkSummaryOf(overview)
	if got.Nodes != 3 || got.Failed != 1 || got.MinScore != 60 || strings.Compare(got.MinName, "node-b") != 0 ||
		got.Score != 80 || strings.Compare(got.Grade, "good") != 0 {
		t.Fatalf("字段映射有误: %+v", got)
	}
	if !got.Available {
		t.Error("有可用节点时 Available 应为 true")
	}
	if got.Error != 3 || got.Warning != 7 {
		t.Fatalf("只应累计 Status=true 且有报告的项，实际 error=%d warning=%d", got.Error, got.Warning)
	}
}

func TestCheckSummaryOfNoAvailableNode(t *testing.T) {
	// 一台都没采到：等级显式 unknown，分值不可用，且不标记 Available
	overview := &systemchecksvc.NodeSummary{Available: 0, Grade: "good", Total: 0}
	got := checkSummaryOf(overview)
	if got.Available {
		t.Error("无可用节点时 Available 应保持 false")
	}
	if strings.Compare(got.Grade, systemchecksvc.GradeUnknown) != 0 {
		t.Fatalf("Grade = %q，期望 %q", got.Grade, systemchecksvc.GradeUnknown)
	}
}
