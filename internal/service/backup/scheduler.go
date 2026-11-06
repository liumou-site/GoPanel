// scheduler.go 定时备份调度器：进程内 robfig/cron，计划变更即 Reload。
package backup

import (
	"sync"

	"github.com/robfig/cron/v3"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// Scheduler 备份计划调度器。
type Scheduler struct {
	mu      sync.Mutex
	cron    *cron.Cron
	entries map[uint]cron.EntryID
	svc     *Service
}

// GlobalScheduler 全局调度器（应用启动时 Start）。
var GlobalScheduler = NewScheduler(Svc)

// NewScheduler 构建调度器。
func NewScheduler(svc *Service) *Scheduler {
	return &Scheduler{
		cron:    cron.New(),
		entries: make(map[uint]cron.EntryID),
		svc:     svc,
	}
}

// Start 启动调度器并装载启用中的计划。
func (s *Scheduler) Start() {
	s.Reload()
	s.cron.Start()
	logger.Info(`备份计划调度器已启动`)
}

// Stop 停止调度器（等待执行中的任务结束）。
func (s *Scheduler) Stop() {
	ctx := s.cron.Stop()
	<-ctx.Done()
}

// Reload 重新装载全部启用计划（计划增删改后调用）。
func (s *Scheduler) Reload() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, entry := range s.entries {
		s.cron.Remove(entry)
		delete(s.entries, id)
	}
	plans, err := s.svc.plans.ListEnabled()
	if err != nil {
		logger.Warn(`备份计划装载失败`, zap.Error(err))
		return
	}
	for _, plan := range plans {
		planId := plan.Id
		spec := plan.Spec
		entry, err := s.cron.AddFunc(spec, func() { s.svc.jobRun(planId) })
		if err != nil {
			logger.Warn(`备份计划表达式非法，已跳过`,
				zap.Uint(`plan_id`, planId),
				zap.String(`spec`, spec),
				zap.Error(err),
			)
			continue
		}
		s.entries[planId] = entry
	}
	logger.Info(`备份计划装载完成`, zap.Int(`count`, len(s.entries)))
}
