package dashboard

import (
	"testing"

	systemchecksvc "cnb.cool/liumou178/GoPanel/internal/service/systemcheck"
)

// 单机部署（nodes=nil）时总览只含本机：这是 SetNodes/CheckOverview 的核心契约。
func TestCheckOverviewSingleNode(t *testing.T) {
	s := New()
	if s == nil {
		t.Fatal("New() 应返回非 nil Service")
	}
	s.SetNodes(nil)

	overview := s.CheckOverview()
	if overview == nil {
		t.Fatal("CheckOverview() 不应返回 nil")
	}
	if overview.Total != 1 {
		t.Fatalf("单机部署 Total = %d，期望 1（只含本机）", overview.Total)
	}
	if len(overview.Items) != 1 {
		t.Fatalf("单机部署 Items 长度 = %d，期望 1", len(overview.Items))
	}
	item := overview.Items[0]
	if item.Kind != systemchecksvc.NodeKindLocal {
		t.Fatalf("唯一条目 Kind = %q，期望 %q", item.Kind, systemchecksvc.NodeKindLocal)
	}
}

// 注入节点能力后不应 panic；返回的总览仍应可读（不保证具体节点数，取决于环境）。
func TestSetNodesDoesNotBreakOverview(t *testing.T) {
	s := New()
	s.SetNodes(nil)
	if got := s.CheckOverview(); got == nil {
		t.Fatal("置空节点能力不应导致总览为 nil")
	}
}
