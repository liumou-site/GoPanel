package container

import (
	"strings"
	"testing"
)

// TestContainerRemoveSummary 批量删除结果文案：成功 / 失败数，明细指向任务日志。
func TestContainerRemoveSummary(t *testing.T) {
	got := containerRemoveSummary(ContainerRemoveResult{Deleted: 3})
	if !strings.Contains(got, `成功 3 个`) || strings.Contains(got, `失败`) {
		t.Fatalf(`全成功文案不符: %q`, got)
	}
	got = containerRemoveSummary(ContainerRemoveResult{Deleted: 2, Failed: 1})
	if !strings.Contains(got, `成功 2 个`) || !strings.Contains(got, `失败 1 个`) ||
		!strings.Contains(got, `任务日志`) {
		t.Fatalf(`带失败文案不符: %q`, got)
	}
}
