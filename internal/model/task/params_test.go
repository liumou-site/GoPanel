package task

import (
	"strings"
	"testing"
)

func TestQueryRequestNormalize(t *testing.T) {
	q := &QueryRequest{Id: " 1 ", Type: " backup ", Status: " done ", Keyword: "  x ", Page: -1, Size: 999}
	q.Normalize()
	if strings.Compare(q.Id, "1") != 0 || strings.Compare(q.Type, "backup") != 0 || strings.Compare(q.Status, "done") != 0 || strings.Compare(q.Keyword, "x") != 0 {
		t.Fatalf("筛选字段未去空白：%+v", q)
	}
	if q.Page != 1 || q.Size != 100 {
		t.Fatalf("分页 = %d/%d，期望 1/100（超上限收敛）", q.Page, q.Size)
	}

	zero := &QueryRequest{}
	zero.Normalize()
	if zero.Page != 1 || zero.Size != 20 {
		t.Fatalf("零值分页 = %d/%d，期望 1/20", zero.Page, zero.Size)
	}
}

func TestQueryRequestParsePage(t *testing.T) {
	q := &QueryRequest{Page: 1, Size: 20}
	q.ParsePage("3", "50")
	if q.Page != 3 || q.Size != 50 {
		t.Fatalf("合法查询串 = %d/%d，期望 3/50", q.Page, q.Size)
	}
	q.ParsePage("abc", "xyz")
	if q.Page != 3 || q.Size != 50 {
		t.Fatalf("非法查询串不应改动原值：%d/%d", q.Page, q.Size)
	}
}

func TestTaskIsTerminalAndNormalizeLogs(t *testing.T) {
	if (&Task{Status: StatusRunning}).IsTerminal() {
		t.Error("running 状态不应视为已结束")
	}
	if !(&Task{Status: "done"}).IsTerminal() {
		t.Error("非 running 状态应视为已结束")
	}
	if got := NormalizeLogs("  line1\nline2  "); strings.Compare(got, "line1\nline2") != 0 {
		t.Fatalf("NormalizeLogs = %q", got)
	}
}
