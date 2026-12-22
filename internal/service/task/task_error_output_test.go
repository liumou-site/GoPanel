// task_error_output_test.go 任务失败原文应完整落库并可查询（不截断长命令输出）。
package task

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

func TestTaskStoresFullCommandOutput(t *testing.T) {
	svc := newTestService(t)
	long := "HEAD_MARKER\n" + strings.Repeat("some output line\n", 1000) + "TAIL_MARKER"
	id, err := svc.Start(StartOptions{Type: taskdata.TypeService, Name: `完整输出测试`},
		Step{Name: `执行`, Fn: func(ctx context.Context, r *Runner) error {
			return gcsexec.ErrorWithOutput(errors.New(`exit status 2`), long)
		}},
	)
	if err != nil {
		t.Fatalf("创建任务失败: %v", err)
	}
	m := waitDone(t, 3*time.Second, svc, id)
	if strings.Compare(m.Status, taskdata.StatusFailed) != 0 {
		t.Fatalf("任务应为失败: %s %s", m.Status, m.ErrorMsg)
	}
	got, err := svc.Get(id)
	if err != nil {
		t.Fatalf("读取任务详情失败: %v", err)
	}
	if !strings.Contains(got.ErrorMsg, `HEAD_MARKER`) || !strings.Contains(got.ErrorMsg, `TAIL_MARKER`) {
		t.Fatalf("失败原文应保留完整输出首尾，实际长度 %d: %q", len(got.ErrorMsg), got.ErrorMsg)
	}
	if len(got.ErrorMsg) <= 500 {
		t.Fatalf("长输出不应被截断到 500 字符内，实际长度 %d", len(got.ErrorMsg))
	}
}
