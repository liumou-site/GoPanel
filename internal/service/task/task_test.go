package task

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	"cnb.cool/liumou178/GoPanel/internal/config"
	taskrepo "cnb.cool/liumou178/GoPanel/internal/repository/task"
	tasklog "cnb.cool/liumou178/GoPanel/internal/service/tasklog"
	"cnb.cool/liumou178/GoPanel/internal/store"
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
	// t.Cleanup 后进先出：先等执行 goroutine 全部退出（它们持有库与日志句柄），
	// 再关库、再恢复单例与日志目录。顺序颠倒就会出现「库已关、goroutine 还在写」
	// 与「TempDir 清理时仍有后台写」——CI 现场 TestTaskRecover 的
	// `TempDir RemoveAll cleanup: directory not empty` 就是这么来的。
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	// 任务日志落在临时目录：别把测试产生的 .task 文件写进仓库工作目录
	tasklog.SetDir(t.TempDir())
	// 替换仓储单例指向测试库
	old := taskRepoSingleton
	taskRepoSingleton = taskrepo.New()
	t.Cleanup(func() { taskRepoSingleton = old }) // 最后执行
	t.Cleanup(func() { tasklog.SetDir(``) })      // 次之
	t.Cleanup(waitRunnersIdle)                    // 最先执行（注册顺序在最后）
	return NewService()
}

// waitRunnersIdle 用例收尾时等所有执行 goroutine 退出（超时只告警，
// 不把「任务真跑完了吗」变成第二处判红点 —— 该断言由 waitDone 负责）。
func waitRunnersIdle() {
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if RunnersIdle() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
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

// waitDone 等任务**真正跑完**（终态可见 + 执行 goroutine 已退出），返回终态任务行。
//
// 回归点（CI 现场，2026-10-29，PR #234 后端规范检查）：
// TestTaskRecover 以
//
//	testing.go:1619: TempDir RemoveAll cleanup: unlinkat ...: directory not empty
//
// 判红。根因不在「恢复」逻辑，而在测试收尾的竞态：断言只等 `IsTerminal()`
// 就往下走，而终态落到任务行之后，执行 goroutine 仍在跑 defer（关闭日志
// 句柄、任务日志轮转），后台写与 t.Cleanup 的 TempDir 清理撞在一起。
// 这里把「等任务跑完」统一成一条口径：状态终态 **且** 执行 goroutine 已退出。
func waitDone(t *testing.T, timeout time.Duration, svc *Service, id string) *taskdata.Task {
	t.Helper()
	var m *taskdata.Task
	waitFor(t, timeout, func() bool {
		got, err := svc.Get(id)
		if err != nil || got == nil || !got.IsTerminal() {
			return false
		}
		m = got
		return RunnersIdle()
	})
	return m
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
	m := waitDone(t, 3*time.Second, svc, id)
	if strings.Compare(m.Status, taskdata.StatusSuccess) != 0 || m.Progress != 100 {
		t.Fatalf("终态错误: %s %d%%", m.Status, m.Progress)
	}
	if step2Seen {
		t.Fatal("步骤二开始时进度应已 ≥50%")
	}
	if strings.Compare(m.Logs, "") == 0 || !strings.Contains(m.Logs, `步骤一`) || !strings.Contains(m.Logs, `步骤二`) {
		t.Fatalf("日志应包含步骤名: %q", m.Logs)
	}
	if strings.Compare(m.CurrentStep, `全部完成`) != 0 {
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
	m := waitDone(t, 3*time.Second, svc, id)
	if strings.Compare(m.Status, taskdata.StatusFailed) != 0 || !strings.Contains(m.ErrorMsg, `boom`) {
		t.Fatalf("终态错误: %s %q", m.Status, m.ErrorMsg)
	}
}

// TestTaskStepPanicRecovered 步骤 panic 应被兜底为任务失败、后续步骤不执行：
// 步骤会跑商店描述等外部数据驱动的逻辑，兜底缺位时 panic 沿 goroutine 顶层
// 直接 crash 面板进程（真实事故：binary 应用误入 docker 计划路径，空编排
// 注入网络声明触发 nil map panic，面板重启连累会话与在跑任务全挂）。
func TestTaskStepPanicRecovered(t *testing.T) {
	svc := newTestService(t)
	id, err := svc.Start(StartOptions{Type: taskdata.TypeApp, Name: `安装 [panic]`},
		Step{Name: `会爆炸的一步`, Fn: func(ctx context.Context, r *Runner) error {
			panic(`boom: assignment to entry in nil map`)
		}},
		Step{Name: `不应执行`, Fn: func(ctx context.Context, r *Runner) error {
			t.Error("panic 后不应继续执行后续步骤")
			return nil
		}},
	)
	if err != nil {
		t.Fatalf("创建任务: %v", err)
	}
	m := waitDone(t, 3*time.Second, svc, id)
	if strings.Compare(m.Status, taskdata.StatusFailed) != 0 || !strings.Contains(m.ErrorMsg, `panic`) {
		t.Fatalf("panic 应兜底为任务失败: %s %q", m.Status, m.ErrorMsg)
	}
}

func TestTaskRecover(t *testing.T) {
	if strings.Compare(runtime.GOOS, "windows") == 0 {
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
	if strings.Compare(m.Status, taskdata.StatusFailed) != 0 {
		t.Fatalf("恢复后状态错误: %s", m.Status)
	}
	// 恢复只改任务行，被打断的步骤仍在跑（这里睡 2s）：必须等它自己退净，
	// 否则它会在收尾（关库 / 清 TempDir）之后继续写日志文件。
	waitFor(t, 5*time.Second, func() bool { return RunnersIdle() })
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
	m := waitDone(t, 3*time.Second, svc, id)
	if strings.Compare(m.Status, taskdata.StatusCanceled) != 0 {
		t.Fatalf("步骤中途取消应记为 canceled: %s %s", m.Status, m.ErrorMsg)
	}
}

// TestTaskStepProgressPersistsWhileRunning 步骤内上报的细粒度进度必须实时落库，
// 不能等步骤结束才更新（否则长步骤期间前端一直显示步骤起点的百分比）。
func TestTaskStepProgressPersistsWhileRunning(t *testing.T) {
	svc := newTestService(t)
	started := make(chan struct{})
	release := make(chan struct{})
	id, err := svc.Start(StartOptions{Type: taskdata.TypeApp, Name: `细粒度进度`},
		Step{Name: `第一步`, Fn: func(ctx context.Context, r *Runner) error {
			close(started)
			r.SetStepProgress(1, 2)
			<-release
			return nil
		}},
		Step{Name: `第二步`, Fn: func(ctx context.Context, r *Runner) error {
			return nil
		}},
	)
	if err != nil {
		t.Fatalf("创建任务: %v", err)
	}
	<-started
	waitFor(t, 2*time.Second, func() bool {
		got, err := svc.Get(id)
		return err == nil && got != nil && got.Progress == 25
	})
	close(release)
	m := waitDone(t, 3*time.Second, svc, id)
	if m.Progress != 100 {
		t.Fatalf("任务结束后进度应为 100%%，实际 %d%%", m.Progress)
	}
}

// TestTaskStepProgressCapsAt99 最后一步上报 100% 时运行中最高只显示 99%，
// 100% 留给任务终态写入，避免进度条提前走满。
func TestTaskStepProgressCapsAt99(t *testing.T) {
	svc := newTestService(t)
	started := make(chan struct{})
	release := make(chan struct{})
	id, err := svc.Start(StartOptions{Type: taskdata.TypeApp, Name: `单步进度`},
		Step{Name: `唯一一步`, Fn: func(ctx context.Context, r *Runner) error {
			r.SetStepPercent(100)
			close(started)
			<-release
			return nil
		}},
	)
	if err != nil {
		t.Fatalf("创建任务: %v", err)
	}
	<-started
	waitFor(t, 2*time.Second, func() bool {
		got, err := svc.Get(id)
		return err == nil && got != nil && got.Progress == 99
	})
	close(release)
	m := waitDone(t, 3*time.Second, svc, id)
	if m.Progress != 100 {
		t.Fatalf("任务结束后进度应为 100%%，实际 %d%%", m.Progress)
	}
}
