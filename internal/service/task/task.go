// Package task 后台任务中心（借鉴 1Panel）：
//
//   - 业务域经 Start 创建任务：任务行立即落库（running），goroutine 后台执行，
//     HTTP 请求只返回任务 ID，无响应超时问题；
//   - 任务按步骤（Step）推进，进度按步骤数折算（0-100），日志追加落库，
//     前端轮询任务详情即可获得实时进度与输出；
//   - 任务终态（成功 / 失败 / 取消）自动接入站内通知（notify.Svc）；
//   - 同资源防重入（同分组 + 资源 ID 存在运行中任务时拒绝创建）；
//   - 面板重启时把遗留的 running 任务批量置为 failed（Recover）。
package task

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	notifysvc "cnb.cool/liumou178/GoPanel/internal/service/notify"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// ErrTaskRunning 同资源已有运行中的任务（防重入）
var ErrTaskRunning = errors.New(`该资源已有正在执行的任务，请稍后再试`)

// ErrForceStopUnsupported 该任务不允许强制终止（如面板升级：中途终止会留下
// 半成品状态）。安装类等「无害任务」才开放强制终止。
var ErrForceStopUnsupported = errors.New(`该任务不支持强制终止，请等待其执行结束`)

// taskPersistMu 串行化「运行器状态落库」与「启动恢复置失败」：两者都写
// 同一行任务状态，若不加锁，恢复写 failed 后运行器可能再把 running 快照
// 覆盖回去（TestTaskRecover 的竞态）。
var taskPersistMu sync.Mutex

// Service 任务中心服务
type Service struct {
	mu        sync.Mutex
	cancels   map[string]cancelEntry // 运行中任务的取消能力（任务 ID → 取消函数 + 是否允许强杀）
	recovered map[string]string      // 本轮被恢复为失败的任务（任务 ID → 失败原因）
}

// FinishHook 任务终态回调：任务结束时（成功 / 失败 / 取消）调用一次，
// 供业务域做收尾（如安装任务失败时把「安装中」的安装记录置为失败）。
type FinishHook func(task *taskdata.Task)

// cancelEntry 运行中任务的取消能力
type cancelEntry struct {
	cancel    func()
	forceStop bool
}

// Svc 任务中心服务单例
var Svc = NewService()

// NewService 创建服务
func NewService() *Service {
	return &Service{cancels: map[string]cancelEntry{}, recovered: map[string]string{}}
}

// Recover 启动恢复：面板重启后，遗留的运行中任务不可能再有执行者，
// 全部置为失败，避免任务中心永远转圈。
func (s *Service) Recover() {
	repo := taskRepo()
	count, err := repo.MarkRunningFailed(`面板重启导致任务中断`)
	if err != nil {
		logger.Warn(`任务中心启动恢复失败`, zap.Error(err))
		return
	}
	if count > 0 {
		logger.Warn(`已把中断的后台任务置为失败`, zap.Int64(`count`, count))
	}
}

// Start 创建并启动后台任务，立即返回任务 ID。
// 同分组同资源的运行中任务未结束时返回 ErrTaskRunning（防重入）。
func (s *Service) Start(opt StartOptions, steps ...Step) (string, error) {
	if len(steps) == 0 {
		return ``, errors.New(`任务至少需要一个步骤`)
	}
	repo := taskRepo()
	if strings.Compare(opt.ResourceUuid, ``) != 0 {
		if running, err := repo.HasRunningByResource(opt.Type, opt.ResourceUuid); err != nil {
			return ``, err
		} else if running {
			return ``, ErrTaskRunning
		}
	}
	return s.launch(repo, opt, steps), nil
}

// Cancel 取消运行中的任务（温和取消：在步骤边界生效，当前步骤执行完才停）。
// 上下文取消会即时传递到进行中的外部命令与镜像拉取：编排更新、安装任务里
// 调 docker compose 的子进程会被终止，镜像拉取循环随即退出。
func (s *Service) Cancel(id string) error {
	return s.stop(id, false)
}

// ForceStop 强制终止运行中的任务：只对 openForceStop 的任务（安装类等无害
// 任务）开放；语义与 Cancel 一致（立即取消上下文，进行中的命令被终止），
// 差别在于这是用户显式要求的「不等待当前步骤」。
func (s *Service) ForceStop(id string) error {
	return s.stop(id, true)
}

// stop 终止运行中的任务。force=true 时校验任务是否开放强制终止。
func (s *Service) stop(id string, force bool) error {
	s.mu.Lock()
	entry, ok := s.cancels[id]
	s.mu.Unlock()
	if !ok {
		// 不在运行表里：要么已结束，要么不存在
		m, err := taskRepo().GetBy(id)
		if err != nil {
			return err
		}
		if m.IsTerminal() {
			return fmt.Errorf(`任务已结束，无需终止`)
		}
		return fmt.Errorf(`任务未在执行（可能因面板重启中断）`)
	}
	if force && !entry.forceStop {
		return ErrForceStopUnsupported
	}
	entry.cancel()
	return nil
}

// recoveredReason 查询任务是否已被启动恢复标记为失败。
func (s *Service) recoveredReason(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.recovered[id]
}

// registerCancel 注册取消能力（返回去注册函数）
func (s *Service) registerCancel(id string, cancel func(), forceStop bool) func() {
	s.mu.Lock()
	s.cancels[id] = cancelEntry{cancel: cancel, forceStop: forceStop}
	if _, exists := s.recovered[id]; !exists {
		s.recovered[id] = ``
	}
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.cancels, id)
		delete(s.recovered, id)
		s.mu.Unlock()
	}
}

// publishTaskNotify 任务终态接入站内通知
func publishTaskNotify(m *taskdata.Task) {
	var level, title, content string
	switch m.Status {
	case taskdata.StatusSuccess:
		level = `info`
		title = fmt.Sprintf(`任务完成：%s`, m.Name)
		content = m.Result
		if strings.Compare(content, ``) == 0 {
			content = `全部步骤执行成功`
		}
	case taskdata.StatusFailed:
		level = `error`
		title = fmt.Sprintf(`任务失败：%s`, m.Name)
		content = m.ErrorMsg
	default:
		level = `warn`
		title = fmt.Sprintf(`任务已取消：%s`, m.Name)
		content = m.ErrorMsg
	}
	notifysvc.Svc.Publish(level, title, content)
}
