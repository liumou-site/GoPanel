package task

import (
	"context"
	"strings"
	"testing"
	"time"

	taskdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/task"
)

// TestTaskReplaceLog 原地进度行：同一 marker 的进度事件应反复覆盖同一行，
// 不产生刷屏日志；不同 marker 各占一行。
func TestTaskReplaceLog(t *testing.T) {
	svc := newTestService(t)
	id, err := svc.Start(StartOptions{Type: taskdata.TypeApp, Name: `进度行测试`},
		Step{Name: `拉取`, Fn: func(ctx context.Context, r *Runner) error {
			// 模拟同一层的多次进度事件（层 ID 作 marker）
			r.ReplaceLog(`abc123`, `%s`, `abc123 Downloading 10.0%`)
			r.ReplaceLog(`abc123`, `%s`, `abc123 Downloading 50.0%`)
			r.ReplaceLog(`abc123`, `%s`, `abc123 Pull complete`)
			// 另一层各占一行
			r.ReplaceLog(`def456`, `%s`, `def456 Downloading 1.0%`)
			r.ReplaceLog(`def456`, `%s`, `def456 Downloading 99.0%`)
			return nil
		}},
		Step{Name: `收尾`, Fn: func(ctx context.Context, r *Runner) error { return nil }},
	)
	if err != nil {
		t.Fatalf(`创建任务: %v`, err)
	}
	waitFor(t, 3*time.Second, func() bool {
		m, err := svc.Get(id)
		return err == nil && m.IsTerminal()
	})
	m, err := svc.Get(id)
	if err != nil {
		t.Fatalf(`读取任务: %v`, err)
	}
	if m.Status != taskdata.StatusSuccess {
		t.Fatalf(`任务应成功: %s %s`, m.Status, m.ErrorMsg)
	}
	if strings.Contains(m.Logs, `10.0%`) || strings.Contains(m.Logs, `50.0%`) || strings.Contains(m.Logs, `1.0%`) {
		t.Fatalf(`中间进度行应被原地覆盖: %q`, m.Logs)
	}
	if strings.Count(m.Logs, `abc123`) != 1 || strings.Count(m.Logs, `def456`) != 1 {
		t.Fatalf(`每个层应各保留一行终态: %q`, m.Logs)
	}
	if !strings.Contains(m.Logs, `abc123 Pull complete`) || !strings.Contains(m.Logs, `def456 Downloading 99.0%`) {
		t.Fatalf(`应保留各层最后一次进度: %q`, m.Logs)
	}
}
