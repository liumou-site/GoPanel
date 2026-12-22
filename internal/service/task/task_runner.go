// task_runner.go 任务执行器：步骤推进、进度折算、日志落**文件**与终态回写。
//
// 日志为什么不落库：任务行内的 logs 文本列曾经承担「实时进度」的职责，
// 但镜像拉取这类任务动辄上千行、且前端每轮询一次就要把全文读一遍，
// 库表与响应体双双被日志撑大。现在日志一律写文件
// （internal/service/tasklog，命名 <任务ID>_<类型>.task），前端读文件实时渲染，
// 任务行只保留状态 / 进度 / 摘要这些结构化字段。
package task

import (
	"context"
	"fmt"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasklog "cnb.cool/liumou178/GoPanel/internal/service/tasklog"

	"github.com/google/uuid"
	"go.uber.org/zap"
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
	ctx    context.Context
	cancel context.CancelFunc
	repo   taskRepoInterface
	unreg  func()
	// onFinish 终态回调（业务域注册，如安装失败时修正安装记录状态）
	onFinish  FinishHook
	flush     time.Time // 上次状态落库时间
	stepIndex int       // 当前步骤下标（从 0 开始）
	stepTotal int       // 总步骤数
	done      bool      // 是否已写入终态（防取消与完成竞态）
	// recovered 返回本任务是否已被启动恢复标记为失败（非空即失败原因）。
	recovered func() string
	// logw 任务日志文件写入器（常驻句柄，任务结束时关闭）
	logw *tasklog.Writer
	// logBroken 日志文件不可写（已告警一次，避免刷屏）
	logBroken bool
	// tail 日志尾部窗口（内存）：覆盖行改写与任务行兜底片段共用，见 task_logtail.go
	tail []string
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
	GetRunningByResource(typ string, resourceUuid string) (*taskdata.Task, error)
	MarkRunningFailed(reason string) (int64, error)
}

// taskRepo 任务仓储单例
var taskRepo = func() taskRepoInterface { return taskRepoSingleton }

// runnerWG 在跑的执行 goroutine 计数：任务行先落终态、goroutine 再收尾
// （关日志句柄 / 日志轮转），两者之间有一个极短但真实存在的窗口。
// 测试要靠它判断「任务真的跑完了」而不是「状态刚可见」——
// 否则 TempDir 清理会与后台写撞车（CI 现场见 task_test.go 的 waitDone）。
// 对外只暴露 RunnersIdle（runner_idle.go）。
var runnerWG atomic.Int64

// Start 创建任务行并异步执行，立即返回任务 ID
func (s *Service) launch(repo taskRepoInterface, opt StartOptions, steps []Step) (string, error) {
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
		return ``, fmt.Errorf(`任务落库失败: %w`, err)
	}
	// 任务日志写入器在整个任务期间常驻：镜像拉取的进度事件是高频的，
	// 每次 open/close 的 syscall 开销会堆成可观比例。打开失败只降级告警。
	// 必须在任务行落库之后再打开 —— 落库失败会提前返回，文件句柄就没人关了。
	if w, err := tasklog.OpenWriter(id, opt.Type); err == nil {
		r.logw = w
	} else {
		r.logBroken = true
		logger.Warn(`任务日志文件不可用（任务照常执行，日志仅保留尾部片段）`,
			zap.String(`id`, id), zap.Error(err))
	}
	r.Logf(`任务创建：%s`, r.data.Name)
	r.unreg = s.registerCancel(id, cancel, opt.ForceStop)
	r.recovered = func() string { return s.recoveredReason(id) }
	r.onFinish = opt.OnFinish
	runnerWG.Add(1)
	go func() {
		defer runnerWG.Add(-1)
		r.run()
	}()
	return id, nil
}

// recoveredStatus 返回启动恢复标记（空串表示未被恢复）。
func (r *Runner) recoveredStatus() string {
	if r.recovered == nil {
		return ``
	}
	return r.recovered()
}

// flushLocked 把当前状态写回数据库（调用方持锁）。
// 任务行只存结构化字段与日志尾部片段，不再承载全量日志正文。
func (r *Runner) flushLocked() {
	r.flush = time.Now()
	taskPersistMu.Lock()
	defer taskPersistMu.Unlock()
	// 启动恢复可能发生在运行器尚未退出时：已置 failed 的任务不能被
	// 后续 persist 的 running 快照覆盖。
	if reason := r.recoveredStatus(); reason != `` && strings.Compare(r.data.Status, taskdata.StatusRunning) == 0 {
		r.data.Status = taskdata.StatusFailed
		r.data.ErrorMsg = reason
	}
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
	defer r.closeLog()
	defer func() {
		// 任务步骤 panic 兜底：步骤会执行商店描述等外部数据驱动的逻辑，
		// 单步缺陷只应让本任务失败，不能拖垮整个面板进程（panic 落到
		// goroutine 顶层会直接 crash，面板重启还会把用户会话与在跑任务全带崩）
		if rec := recover(); rec != nil {
			logger.Error(`任务步骤 panic（已兜底为任务失败）`,
				zap.String(`id`, r.data.Id),
				zap.String(`step`, r.data.CurrentStep),
				zap.Any(`panic`, rec),
				zap.String(`stack`, string(debug.Stack())))
			r.finish(taskdata.StatusFailed,
				fmt.Sprintf(`任务内部异常（panic: %v），请反馈并附任务日志`, rec))
		}
	}()
	defer func() {
		// 任务结束即轮转一次：目录里最多保留配置的份数（默认 200），
		// 超出按修改时间删最旧 —— 轮转落在任务边界，不在热路径上做目录扫描
		if removed := tasklog.Rotate(); removed > 0 {
			logger.Info(`任务日志轮转`, zap.Int(`removed`, removed))
		}
	}()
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
		r.stepIndex = i
		r.stepTotal = total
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

// closeLog 关闭任务日志文件句柄（任务结束调用，幂等）
func (r *Runner) closeLog() {
	r.logw.Close()
}

// finish 写入终态并推送通知（幂等：取消与完成竞态时以先到者为准）
func (r *Runner) finish(status, msg string) {
	r.mu.Lock()
	if r.done {
		r.mu.Unlock()
		return
	}
	// 已被启动恢复标记为失败：后续即使步骤正常返回，也保留失败终态。
	if reason := r.recoveredStatus(); reason != `` {
		status, msg = taskdata.StatusFailed, reason
	}
	r.done = true
	r.data.Status = status
	if strings.Compare(msg, ``) != 0 {
		r.data.ErrorMsg = msg
	}
	if strings.Compare(status, taskdata.StatusSuccess) == 0 {
		r.data.Progress = 100
	}
	r.flushLocked()
	r.mu.Unlock()

	// 终态落进日志文件尾部：只读日志文件也能看到任务结论
	switch status {
	case taskdata.StatusSuccess:
		if strings.Compare(r.data.Result, ``) != 0 {
			r.Logf(`✅ 任务完成：%s`, r.data.Result)
		} else {
			r.Logf(`✅ 任务完成`)
		}
	case taskdata.StatusFailed:
		r.Logf(`❌ 任务失败：%s`, msg)
	default:
		r.Logf(`⚠ 任务已取消：%s`, msg)
	}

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
