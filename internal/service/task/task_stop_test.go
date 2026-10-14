package task

import (
	"context"
	"errors"
	"testing"
	"time"

	taskdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/task"
)

// TestForceStopAllowed 允许强杀的任务：强制终止立即取消上下文并记为已取消
func TestForceStopAllowed(t *testing.T) {
	svc := newTestService(t)
	released := make(chan struct{})
	defer close(released)
	started := make(chan struct{})
	id, err := svc.Start(StartOptions{
		Type: taskdata.TypeApp, Operate: taskdata.OperateInstall, Name: `安装 [x]`, ForceStop: true,
	}, Step{Name: `长步骤`, Fn: func(ctx context.Context, r *Runner) error {
		close(started)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-released:
			return nil
		}
	}})
	if err != nil {
		t.Fatalf(`创建任务: %v`, err)
	}
	<-started
	if err := svc.ForceStop(id); err != nil {
		t.Fatalf(`强制终止应被接受: %v`, err)
	}
	waitFor(t, 3*time.Second, func() bool {
		m, err := svc.Get(id)
		return err == nil && m.IsTerminal()
	})
	m, err := svc.Get(id)
	if err != nil {
		t.Fatalf(`读取任务: %v`, err)
	}
	if m.Status != taskdata.StatusCanceled {
		t.Fatalf(`强制终止后应为 canceled，实际 %s`, m.Status)
	}
}

// TestForceStopRejected 未开放强杀的任务（如面板升级）应被明确拒绝
func TestForceStopRejected(t *testing.T) {
	svc := newTestService(t)
	released := make(chan struct{})
	defer close(released)
	id, err := svc.Start(StartOptions{
		Type: taskdata.TypeUpgrade, Operate: taskdata.OperateUpgrade, Name: `升级 [面板]`,
	}, Step{Name: `长步骤`, Fn: func(ctx context.Context, r *Runner) error {
		<-released
		return nil
	}})
	if err != nil {
		t.Fatalf(`创建任务: %v`, err)
	}
	if err := svc.ForceStop(id); !errors.Is(err, ErrForceStopUnsupported) {
		t.Fatalf(`应拒绝强制终止，实际: %v`, err)
	}
	// 温和取消仍可用
	if err := svc.Cancel(id); err != nil {
		t.Fatalf(`取消应被接受: %v`, err)
	}
	// 等任务真正结束：否则 goroutine 活过 t.Cleanup，任务日志会写到
	// 已恢复默认的目录（把 .task 文件漏进仓库工作目录）
	waitFor(t, 3*time.Second, func() bool {
		m, err := svc.Get(id)
		return err == nil && m.IsTerminal()
	})
}

// TestFinishHook 终态回调在任务结束时触发一次，并被清理
func TestFinishHook(t *testing.T) {
	svc := newTestService(t)
	calls := make(chan string, 4)
	id, err := svc.Start(StartOptions{
		Type: taskdata.TypeApp, Name: `回调测试`,
		OnFinish: func(m *taskdata.Task) { calls <- m.Status },
	}, Step{Name: `失败步骤`, Fn: func(ctx context.Context, r *Runner) error {
		return errors.New(`boom`)
	}})
	if err != nil {
		t.Fatalf(`创建任务: %v`, err)
	}
	waitFor(t, 3*time.Second, func() bool {
		m, err := svc.Get(id)
		return err == nil && m.IsTerminal()
	})
	select {
	case status := <-calls:
		if status != taskdata.StatusFailed {
			t.Fatalf(`回调状态应为 failed，实际 %s`, status)
		}
	case <-time.After(2 * time.Second):
		t.Fatal(`终态回调未触发`)
	}
	select {
	case <-calls:
		t.Fatal(`终态回调应只触发一次`)
	case <-time.After(200 * time.Millisecond):
	}
}
