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
	"sync"

	taskdata "cnb.cool/liumou.site/GoPanel/internal/model/task"

	notifysvc "cnb.cool/liumou.site/GoPanel/internal/service/notify"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"

	"go.uber.org/zap"
)

// ErrTaskRunning 同资源已有运行中的任务（防重入）
var ErrTaskRunning = errors.New(`该资源已有正在执行的任务，请稍后再试`)

// Service 任务中心服务
type Service struct {
	mu      sync.Mutex
	cancels map[string]contextCancelFunc // 运行中任务的取消函数（任务 ID → cancel）
}

// contextCancelFunc 取消函数别名
type contextCancelFunc = func()

// Svc 任务中心服务单例
var Svc = NewService()

// NewService 创建服务
func NewService() *Service {
	return &Service{cancels: map[string]contextCancelFunc{}}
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
	if opt.ResourceId > 0 {
		if running, err := repo.HasRunningByResource(opt.Type, opt.ResourceId); err != nil {
			return ``, err
		} else if running {
			return ``, ErrTaskRunning
		}
	}
	return s.launch(repo, opt, steps), nil
}

// Cancel 取消运行中的任务（在步骤边界生效；进行中的外部命令不受影响）
func (s *Service) Cancel(id string) error {
	s.mu.Lock()
	cancel, ok := s.cancels[id]
	s.mu.Unlock()
	if !ok {
		// 不在运行表里：要么已结束，要么不存在
		m, err := taskRepo().GetBy(id)
		if err != nil {
			return err
		}
		if m.IsTerminal() {
			return fmt.Errorf(`任务已结束，无需取消`)
		}
		return fmt.Errorf(`任务未在执行（可能因面板重启中断）`)
	}
	cancel()
	return nil
}

// registerCancel 注册取消函数（返回去注册函数）
func (s *Service) registerCancel(id string, cancel contextCancelFunc) func() {
	s.mu.Lock()
	s.cancels[id] = cancel
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.cancels, id)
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
		if content == `` {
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
