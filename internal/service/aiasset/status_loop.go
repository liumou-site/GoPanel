package aiasset

import (
	"time"

	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	aiassetdata "cnb.cool/liumou178/GoPanel/internal/model/aiasset"
)

const (
	statusLoopInterval     = 5 * time.Minute
	statusLoopInitialDelay = 15 * time.Second
)

// StartStatusLoop 启动后台状态/余额巡检（进程内单例，上一轮未结束则跳过本轮）。
func (s *Service) StartStatusLoop() {
	s.loopOnce.Do(func() {
		go func() {
			time.Sleep(statusLoopInitialDelay)
			ticker := time.NewTicker(statusLoopInterval)
			defer ticker.Stop()
			for {
				s.runSweepIfIdle()
				<-ticker.C
			}
		}()
		logger.Info(`AI 平台账户状态巡检已启动`,
			zap.Duration(`interval`, statusLoopInterval), zap.Duration(`initial_delay`, statusLoopInitialDelay))
	})
}

func (s *Service) runSweepIfIdle() {
	if s.sweepOnce == nil || !s.sweepOnce.CompareAndSwap(false, true) {
		return
	}
	defer s.sweepOnce.Store(false)
	summary, err := s.RefreshAll(aiassetdata.RefreshAll)
	if err != nil {
		logger.Warn(`AI 平台账户巡检失败`, zap.Error(err))
		return
	}
	logger.Debug(`AI 平台账户巡检完成`,
		zap.Int(`total`, summary.Total), zap.Int(`failed`, summary.Failed))
}
