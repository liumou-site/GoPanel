// task_runner.go 任务执行器：步骤推进、进度折算、日志追加落库与终态回写。
package task

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	taskdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/task"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// 日志与刷新节流参数
const (
	// maxLogLines 任务日志上限（行），超出丢最旧
	maxLogLines = 400
	// logFlushInterval 日志落库节流间隔（步骤边界必定落库）
	logFlushInterval = time.Second
)

// StepFunc 步骤执行函数（ctx 取消 / r.Logf 记录过程输出）
type StepFunc func(ctx context.Context, r *Runner) error

// Step 任务步骤
type Step struct {
	Name string   // 步骤名（进度展示）
	Fn   StepFunc // 执行逻辑
}

// StartOptions 任务创建参数
type StartOptions struct {
	Type         string // 分组（taskdata.TypeApp 等）
	Operate      string // 操作（taskdata.OperateInstall 等）
	Name         string // 显示名，如「安装 [nginx]」
	ResourceUuid string // 关联资源 UUID（防重入粒度，空表示不防重入）
	// ForceStop 是否开放「强制终止」：安装类等**无害任务**置 true（中途终止只
	// 留下可重装的半成品）；面板升级等中途终止会损坏运行状态的任务保持 false。
	ForceStop bool
	// OnFinish 终态回调（可选）：任务结束（成功 / 失败 / 取消）时触发一次。
	// 与任务同时注册，避免「步骤跑得太快、回调还没挂上任务就结束了」的竞态。
	OnFinish FinishHook
}

// Runner 任务执行器
type Runner struct {
	mu     sync.Mutex
	data   taskdata.Task
	steps  []Step
	logs   []string
	ctx    context.Context
	cancel context.CancelFunc
	repo   taskRepoInterface
	unreg  func()
	// onFinish 终态回调（业务域注册，如安装失败时修正安装记录状态）
	onFinish FinishHook
	flush    time.Time // 上次日志落库时间
	done     bool      // 是否已写入终态（防取消与完成竞态）
}

// taskRepoInterface 仓储能力集（便于测试替换）
type taskRepoInterface interface {
	Create(m *taskdata.Task) error
	Update(m *taskdata.Task) error
	GetBy(id string) (*taskdata.Task, error)
	List(query *taskdata.QueryRequest) ([]*taskdata.Task, int64, error)
	Delete(id string) error
	CountRunning() (int64, error)
	HasRunningByResource(typ string, resourceUuid string) (bool, error)
	MarkRunningFailed(reason string) (int64, error)
}

// taskRepo 任务仓储单例
var taskRepo = func() taskRepoInterface { return taskRepoSingleton }

// Start 创建任务行并异步执行，立即返回任务 ID
func (s *Service) launch(repo taskRepoInterface, opt StartOptions, steps []Step) string {
	ctx, cancel := context.WithCancel(context.Background())
	id := uuid.NewString()
	r := &Runner{
		data: taskdata.Task{
			Id:           id,
			Type:         opt.Type,
			Operate:      opt.Operate,
			ResourceUuid: opt.ResourceUuid,
			Name:         opt.Name,
			Status:       taskdata.StatusRunning,
			ForceStop:    opt.ForceStop,
		},
		steps:  steps,
		ctx:    ctx,
		cancel: cancel,
		repo:   repo,
	}
	if err := repo.Create(&r.data); err != nil {
		cancel()
		logger.Error(`任务落库失败`, zap.String(`name`, opt.Name), zap.Error(err))
		return ``
	}
	r.unreg = s.registerCancel(id, cancel, opt.ForceStop)
	r.onFinish = opt.OnFinish
	go r.run()
	return id
}

// Logf 追加一条过程日志（自动带时间前缀；节流落库）
func (r *Runner) Logf(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	line := time.Now().Format(`15:04:05 `) + fmt.Sprintf(format, args...)
	r.logs = append(r.logs, line)
	if len(r.logs) > maxLogLines {
		r.logs = r.logs[len(r.logs)-maxLogLines:]
	}
	if time.Since(r.flush) >= logFlushInterval {
		r.flushLocked()
	}
}

// ReplaceLog 原地改写包含 marker 的最近一条日志行（不存在则追加），
// 用于镜像分层拉取进度：同一层 ID 的进度事件反复覆盖同一行，避免刷屏。
// 节流落库策略与 Logf 一致。
func (r *Runner) ReplaceLog(marker, format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	line := time.Now().Format(`15:04:05 `) + fmt.Sprintf(format, args...)
	replaced := false
	for i := len(r.logs) - 1; i >= 0; i-- {
		if strings.Contains(r.logs[i], marker) {
			r.logs[i] = line
			replaced = true
			break
		}
	}
	if !replaced {
		r.logs = append(r.logs, line)
		if len(r.logs) > maxLogLines {
			r.logs = r.logs[len(r.logs)-maxLogLines:]
		}
	}
	if time.Since(r.flush) >= logFlushInterval {
		r.flushLocked()
	}
}

// SetResult 记录成功摘要（如「证书 example.com 有效期至 2027-01-02」）。
//
// 步骤里拿到对用户有意义的结论时调用：任务终态通知与前端进度页都会展示它，
// 比统一的「全部步骤执行成功」更有信息量。
func (r *Runner) SetResult(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	text := fmt.Sprintf(format, args...)
	if len(text) > 500 {
		text = text[:500]
	}
	r.data.Result = text
}

// joinLogs 拼接日志缓冲
func (r *Runner) joinLogs() string {
	return strings.Join(r.logs, "\n")
}

// flushLocked 把当前状态与日志写回数据库（调用方持锁）
func (r *Runner) flushLocked() {
	r.flush = time.Now()
	r.data.Logs = r.joinLogs()
	if err := r.repo.Update(&r.data); err != nil {
		logger.Warn(`任务状态落库失败`, zap.String(`id`, r.data.Id), zap.Error(err))
	}
}

// persist 落库（外部入口，自动加锁）
func (r *Runner) persist() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.flushLocked()
}

// run 顺序执行全部步骤（goroutine 入口）
func (r *Runner) run() {
	defer r.unreg()
	total := len(r.steps)
	for i, step := range r.steps {
		// 取消检查：在步骤边界生效
		if r.ctx.Err() != nil {
			r.finish(taskdata.StatusCanceled, `任务已取消`)
			return
		}
		r.mu.Lock()
		r.data.CurrentStep = step.Name
		r.data.Progress = i * 100 / total
		r.mu.Unlock()
		r.Logf(`▶ 开始：%s`, step.Name)
		r.persist()
		if err := step.Fn(r.ctx, r); err != nil {
			if r.ctx.Err() != nil {
				// 步骤因取消而中断（如镜像拉取被中途打断）→ 记为已取消而非失败
				r.finish(taskdata.StatusCanceled, `任务已取消`)
				return
			}
			r.finish(taskdata.StatusFailed, err.Error())
			return
		}
		r.Logf(`✔ 完成：%s`, step.Name)
	}
	r.mu.Lock()
	r.data.Progress = 100
	r.data.CurrentStep = `全部完成`
	r.mu.Unlock()
	r.finish(taskdata.StatusSuccess, ``)
}

// finish 写入终态并推送通知（幂等：取消与完成竞态时以先到者为准）
func (r *Runner) finish(status, msg string) {
	r.mu.Lock()
	if r.done {
		r.mu.Unlock()
		return
	}
	r.done = true
	r.data.Status = status
	if msg != `` {
		r.data.ErrorMsg = msg
	}
	if status == taskdata.StatusSuccess {
		r.data.Progress = 100
	}
	r.flushLocked()
	r.mu.Unlock()

	if r.onFinish != nil {
		r.onFinish(&r.data)
	}
	publishTaskNotify(&r.data)
	log := logger.Info
	switch status {
	case taskdata.StatusFailed:
		log = logger.Error
	case taskdata.StatusCanceled:
		log = logger.Warn
	}
	log(`后台任务结束`,
		zap.String(`id`, r.data.Id), zap.String(`name`, r.data.Name),
		zap.String(`status`, status), zap.String(`error`, msg))
}
