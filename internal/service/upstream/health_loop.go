// health_loop.go 上游健康检测的后台不间断巡检：面板启动即开始，
// 固定周期巡检启用状态的上游；上一轮未结束则跳过本轮，避免慢节点
// 超时叠加造成堆积。探测与落库逻辑见 health.go。
package upstream

import (
	"sync/atomic"
	"time"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"

	"go.uber.org/zap"
)

// 巡检节奏
const (
	// healthCheckInterval 后台巡检周期
	healthCheckInterval = time.Minute
	// healthCheckInitialDelay 启动后首次巡检的延迟（等服务与网络就绪）
	healthCheckInitialDelay = 15 * time.Second
)

// StartHealthLoop 启动后台不间断巡检（进程内单例，60s 周期）。
// 上一轮未结束则跳过本轮，避免慢节点超时叠加造成堆积。
func (s *Service) StartHealthLoop() {
	s.healthOnce.Do(func() {
		go func() {
			time.Sleep(healthCheckInitialDelay)
			ticker := time.NewTicker(healthCheckInterval)
			defer ticker.Stop()
			s.sweepOnce = new(atomic.Bool)
			for {
				s.runSweepIfIdle()
				<-ticker.C
			}
		}()
		logger.Info(`上游健康检测后台巡检已启动`,
			zap.Duration(`interval`, healthCheckInterval), zap.Duration(`initial_delay`, healthCheckInitialDelay))
	})
}

// runSweepIfIdle 执行一轮全量巡检（上一轮未结束时跳过）。
func (s *Service) runSweepIfIdle() {
	if s.sweepOnce == nil || !s.sweepOnce.CompareAndSwap(false, true) {
		return
	}
	defer s.sweepOnce.Store(false)
	summary, err := s.CheckAll()
	if err != nil {
		logger.Warn(`上游健康检测巡检失败`, zap.Error(err))
		return
	}
	logger.Debug(`上游健康检测巡检完成`,
		zap.Int(`total`, summary.Total), zap.Int(`online`, summary.Online), zap.Int(`offline`, summary.Offline))
}
