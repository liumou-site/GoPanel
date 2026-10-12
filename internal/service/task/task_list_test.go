package task

import (
	"context"
	"testing"

	taskdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/task"
)

// TestTaskListFilters 任务列表在「不带任何筛选」时也必须可用。
//
// 回归点：仓储的条件构造原先只在有筛选时才拼条件、从不 Model(&Task{})，
// 于是无条件查询的 Count 以「Table not set」失败——任务中心首屏（无状态/关键字筛选）
// 直接打不开。这里同时覆盖无筛选与带状态/关键字筛选三种情况。
func TestTaskListFilters(t *testing.T) {
	svc := newTestService(t)
	id, err := svc.Start(StartOptions{Type: taskdata.TypeApp, Name: `列表用任务`},
		Step{Name: `一步`, Fn: func(context.Context, *Runner) error { return nil }})
	if err != nil {
		t.Fatalf(`创建任务: %v`, err)
	}
	waitFor(t, 3e9, func() bool {
		m, _ := svc.Get(id)
		return m != nil && m.IsTerminal()
	})

	list, total, err := svc.List(&taskdata.QueryRequest{Page: 1, Size: 10})
	if err != nil {
		t.Fatalf(`无筛选列表失败: %v`, err)
	}
	if total != 1 || len(list) != 1 {
		t.Fatalf(`无筛选列表结果不符: total=%d len=%d`, total, len(list))
	}
	if list[0].Logs != `` {
		t.Errorf(`列表不应返回日志正文: %q`, list[0].Logs)
	}

	byStatus, _, err := svc.List(&taskdata.QueryRequest{Page: 1, Size: 10, Status: taskdata.StatusSuccess})
	if err != nil || len(byStatus) != 1 {
		t.Fatalf(`按状态筛选失败: %d %v`, len(byStatus), err)
	}
	byKeyword, _, err := svc.List(&taskdata.QueryRequest{Page: 1, Size: 10, Keyword: `列表用`})
	if err != nil || len(byKeyword) != 1 {
		t.Fatalf(`按关键字筛选失败: %d %v`, len(byKeyword), err)
	}
	empty, _, err := svc.List(&taskdata.QueryRequest{Page: 1, Size: 10, Keyword: `不存在的任务`})
	if err != nil || len(empty) != 0 {
		t.Fatalf(`无命中时应为空: %d %v`, len(empty), err)
	}
}
