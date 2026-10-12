// conn_scheduler.go DNS 账号连接状态的后台定时检测调度器。
//
// 调度策略（与证书续签 Renewer 同一模式）：
//   - 启动后延迟一轮再跑，避免与安装向导 / 数据库初始化竞争；
//   - 每轮读取设置，未启用则跳过；周期变更下一轮即生效，无需重启；
//   - 上一轮未结束时跳过本轮，避免检测任务堆积；
//   - 并发检测（CheckAllConcurrent），单个账号失败只影响自身状态。
package dnsaccount

import (
	"context"
	"sync"
	"time"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"

	"go.uber.org/zap"
)

const (
	// connBootDelay 启动后首轮延迟
	connBootDelay = 2 * time.Minute
	// connRoundTimeout 单轮检测总超时
	connRoundTimeout = 10 * time.Minute
)

// ConnScheduler 连接状态定时检测调度器
type ConnScheduler struct {
	service  *Service      // DNS 账号服务（执行检测）
	stopCh   chan struct{} // 停止信号通道
	stopOnce sync.Once     // 确保 Stop 只关闭一次通道
	running  sync.Mutex    // 防止上一轮未结束时重复触发
	started  sync.Once     // 保证 Start 只生效一次
}

// NewConnScheduler 构建调度器
func NewConnScheduler(svc *Service) *ConnScheduler {
	return &ConnScheduler{service: svc, stopCh: make(chan struct{})}
}

// Start 启动后台调度（幂等）
func (s *ConnScheduler) Start() {
	s.started.Do(func() {
		go s.loop()
		logger.Info(`DNS 账号连接定时检测调度已启动`)
	})
}

// Stop 停止调度
func (s *ConnScheduler) Stop() {
	s.stopOnce.Do(func() { close(s.stopCh) })
}

// loop 调度主循环
func (s *ConnScheduler) loop() {
	timer := time.NewTimer(connBootDelay)
	defer timer.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-timer.C:
		}
		s.RunOnce()
		timer.Reset(s.currentInterval())
	}
}

// currentInterval 读取当前调度间隔（来自设置）
func (s *ConnScheduler) currentInterval() time.Duration {
	settings := ConnCheckSettingsGet()
	return time.Duration(settings.IntervalMinutes) * time.Minute
}

// RunOnce 执行一轮检测（返回 (连通数, 失败数)；未启用或上轮未结束则返回 0,0）
func (s *ConnScheduler) RunOnce() (int, int) {
	if !ConnCheckSettingsGet().Enabled {
		return 0, 0
	}
	if !s.running.TryLock() {
		logger.Warn(`上一轮 DNS 账号连接检测尚未结束，跳过本轮`)
		return 0, 0
	}
	defer s.running.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), connRoundTimeout)
	defer cancel()
	res, err := s.service.CheckAllConcurrent(ctx)
	if err != nil {
		logger.Warn(`DNS 账号连接定时检测失败（数据库可能尚未连接）`, zap.Error(err))
		return 0, 0
	}
	return res.OK, res.Fail
}

// GlobalConnScheduler 全局调度器（应用启动时启动）
var GlobalConnScheduler = NewConnScheduler(NewService())
