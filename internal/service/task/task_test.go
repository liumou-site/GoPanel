package task

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	taskdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/task"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/config"
	taskrepo "cnb.cool/liumou_site/Panel/GoPanel/internal/repository/task"
	tasklog "cnb.cool/liumou_site/Panel/GoPanel/internal/service/tasklog"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/store"
)

// 任务中心冒烟：内存 SQLite 起库，验证任务落库、步骤推进、进度折算、
// 失败终态与重启恢复（通知为进程内环形缓冲，无需断言）。

func newTestService(t *testing.T) *Service {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "task.db")})
	if err != nil {
		t.Fatalf("打开测试库失败: %v", err)
	}
	if err := db.AutoMigrate(&taskdata.Task{}); err != nil {
		t.Fatalf("迁移任务表失败: %v", err)
	}
	store.SetDefault(db)
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	// 替换仓储单例指向测试库
	old := taskRepoSingleton
	taskRepoSingleton = taskrepo.New()
	t.Cleanup(func() { taskRepoSingleton = old })
	// 任务日志落在临时目录：别把测试产生的 .task 文件写进仓库工作目录
	tasklog.SetDir(t.TempDir())
	t.Cleanup(func() { tasklog.SetDir(``) })
	return NewService()
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("等待条件超时")
}

func TestTaskRunSuccess(t *testing.T) {
	svc := newTestService(t)
	var step2Seen bool
	id, err := svc.Start(StartOptions{Type: taskdata.TypeApp, Operate: taskdata.OperateInstall, Name: `安装 [test]`},
		Step{Name: `步骤一`, Fn: func(ctx context.Context, r *Runner) error {
			r.Logf(`处理中`)
			return nil
		}},
		Step{Name: `步骤二`, Fn: func(ctx context.Context, r *Runner) error {
			if r.data.Progress < 50 {
				step2Seen = true // 步骤二开始时进度应已到 50%
			}
			return nil
		}},
	)
	if err != nil {
		t.Fatalf("创建任务: %v", err)
	}
	waitFor(t, 3*time.Second, func() bool {
		m, err := svc.Get(id)
		return err == nil && m.IsTerminal()
	})
	m, err := svc.Get(id)
	if err != nil {
		t.Fatalf("读取任务: %v", err)
	}
	if m.Status != taskdata.StatusSuccess || m.Progress != 100 {
		t.Fatalf("终态错误: %s %d%%", m.Status, m.Progress)
	}
	if step2Seen {
		t.Fatal("步骤二开始时进度应已 ≥50%")
	}
	if m.Logs == "" || !strings.Contains(m.Logs, `步骤一`) || !strings.Contains(m.Logs, `步骤二`) {
		t.Fatalf("日志应包含步骤名: %q", m.Logs)
	}
	if m.CurrentStep != `全部完成` {
		t.Fatalf("当前步骤应为全部完成: %q", m.CurrentStep)
	}
}

func TestTaskRunFailed(t *testing.T) {
	svc := newTestService(t)
	id, err := svc.Start(StartOptions{Type: taskdata.TypeApp, Name: `安装 [bad]`},
		Step{Name: `会失败的一步`, Fn: func(ctx context.Context, r *Runner) error {
			return errors.New(`boom`)
		}},
		Step{Name: `不应执行`, Fn: func(ctx context.Context, r *Runner) error {
			t.Error("失败后不应继续执行后续步骤")
			return nil
		}},
	)
	if err != nil {
		t.Fatalf("创建任务: %v", err)
	}
	waitFor(t, 3*time.Second, func() bool {
		m, err := svc.Get(id)
		return err == nil && m.IsTerminal()
	})
	m, err := svc.Get(id)
	if err != nil {
		t.Fatalf("读取任务失败: %v", err)
	}
	if m.Status != taskdata.StatusFailed || !strings.Contains(m.ErrorMsg, `boom`) {
		t.Fatalf("终态错误: %s %q", m.Status, m.ErrorMsg)
	}
}

func TestTaskRecover(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 文件锁/权限位语义不同（目标环境 Linux），Windows 下跳过")
	}
	svc := newTestService(t)
	id, err := svc.Start(StartOptions{Type: taskdata.TypeApp, Name: `安装 [stuck]`},
		Step{Name: `长步骤`, Fn: func(ctx context.Context, r *Runner) error {
			time.Sleep(2 * time.Second)
			return nil
		}},
	)
	if err != nil {
		t.Fatalf("创建任务: %v", err)
	}
	// 任务运行中直接执行恢复：running → failed
	count, err := svc.MarkRunningFailed(`面板重启导致任务中断`)
	if err != nil || count != 1 {
		t.Fatalf("恢复应置失败 1 个任务: %d %v", count, err)
	}
	m, err := svc.Get(id)
	if err != nil {
		t.Fatalf("读取任务失败: %v", err)
	}
	if m.Status != taskdata.StatusFailed {
		t.Fatalf("恢复后状态错误: %s", m.Status)
	}
}

// TestTaskCancelMidStep 步骤中途取消（如镜像拉取被打断）应记为已取消而非失败。
func TestTaskCancelMidStep(t *testing.T) {
	svc := newTestService(t)
	started := make(chan struct{})
	id, err := svc.Start(StartOptions{Type: taskdata.TypeDocker, Name: `更新编排 [cancel]`},
		Step{Name: `可中断的长步骤`, Fn: func(ctx context.Context, r *Runner) error {
			close(started)
			<-ctx.Done()
			return ctx.Err()
		}},
	)
	if err != nil {
		t.Fatalf("创建任务: %v", err)
	}
	<-started
	if err := svc.Cancel(id); err != nil {
		t.Fatalf("取消任务: %v", err)
	}
	waitFor(t, 3*time.Second, func() bool {
		m, err := svc.Get(id)
		return err == nil && m.IsTerminal()
	})
	m, err := svc.Get(id)
	if err != nil {
		t.Fatalf("读取任务失败: %v", err)
	}
	if m.Status != taskdata.StatusCanceled {
		t.Fatalf("步骤中途取消应记为 canceled: %s %s", m.Status, m.ErrorMsg)
	}
}
