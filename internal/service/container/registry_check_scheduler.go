// registry_check_scheduler.go 镜像仓库凭据后台定时检测调度器。
//
// 与 DNS 账号连接检测同一模式：
//   - 启动后延迟一轮再跑，避免与安装向导 / 数据库初始化竞争；
//   - 每轮读取设置，未启用则跳过；周期变更下一轮即生效；
//   - 上一轮未结束时跳过本轮，避免检测堆积。
package container

import (
	"sync"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

const (
	// registryCheckBootDelay 启动后首轮延迟
	registryCheckBootDelay = 2 * time.Minute
)

// RegistryCheckScheduler 镜像仓库凭据定时检测调度器。
type RegistryCheckScheduler struct {
	stopCh   chan struct{}
	wakeCh   chan struct{}
	stopOnce sync.Once
	started  sync.Once
	running  sync.Mutex
}

// GlobalRegistryCheckScheduler 全局调度器（服务启动时启动）。
var GlobalRegistryCheckScheduler = &RegistryCheckScheduler{
	stopCh: make(chan struct{}),
	wakeCh: make(chan struct{}, 1),
}

// Start 启动后台调度（幂等）。
func (s *RegistryCheckScheduler) Start() {
	s.started.Do(func() {
		go s.loop()
		logger.Info(`镜像仓库凭据定时检测调度已启动`)
	})
}

// Stop 停止调度。
func (s *RegistryCheckScheduler) Stop() {
	s.stopOnce.Do(func() { close(s.stopCh) })
}

func (s *RegistryCheckScheduler) loop() {
	timer := time.NewTimer(registryCheckBootDelay)
	defer timer.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-s.wakeCh:
			// 设置保存后立即按新开关 / 周期跑一轮，不必等旧定时器到点
		case <-timer.C:
		}
		s.RunOnce()
		timer.Reset(s.currentInterval())
	}
}

// Wake 唤醒调度器立即执行一轮（设置保存后调用；未启用时 RunOnce 会直接跳过）。
func (s *RegistryCheckScheduler) Wake() {
	if s == nil {
		return
	}
	select {
	case s.wakeCh <- struct{}{}:
	default:
	}
}

func (s *RegistryCheckScheduler) currentInterval() time.Duration {
	settings := RegistryCheckSettingsGet()
	return time.Duration(settings.IntervalMinutes) * time.Minute
}

// RunOnce 执行一轮检测；未启用或上一轮未结束返回 0,0。
func (s *RegistryCheckScheduler) RunOnce() (int, int) {
	if !RegistryCheckSettingsGet().Enabled {
		return 0, 0
	}
	if !s.running.TryLock() {
		logger.Warn(`上一轮镜像仓库凭据检测尚未结束，跳过本轮`)
		return 0, 0
	}
	defer s.running.Unlock()
	ok, fail := Svc.CheckAllRegistries()
	logger.Info(`镜像仓库凭据定时检测完成`, zap.Int(`ok`, ok), zap.Int(`fail`, fail))
	return ok, fail
}
