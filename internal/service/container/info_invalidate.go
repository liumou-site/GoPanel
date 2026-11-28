package container

import (
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"go.uber.org/zap"
)

// InvalidateInfo 写操作后标记动态缓存过期，并异步刷新一次。
func (s *Service) InvalidateInfo() {
	s.info.mu.Lock()
	s.info.dynamicAt = time.Time{}
	start := !s.info.collecting
	if start {
		s.info.collecting = true
	}
	static := s.info.static
	s.info.mu.Unlock()
	if start {
		go s.refreshTwoPhase(static, `写操作后刷新`)
	}
}

// InvalidateStaticInfo daemon 重启/配置变更后清空静态快照，下一轮重采。
func (s *Service) InvalidateStaticInfo() {
	s.info.mu.Lock()
	s.info.static = nil
	s.info.mu.Unlock()
	s.statusMu.Lock()
	s.statusCache = nil
	s.statusMu.Unlock()
	s.InvalidateInfo()
}

// RefreshAfterEngineSwitch 引擎切换后同步重建概览缓存。
//
// 只清缓存的话，下一轮刷新到达前 Info() 会把上一份快照（旧引擎的计数与
// 磁盘占用）照常返回，用户切完引擎看到的还是旧引擎数据。这里在保存请求内
// 同步采一轮新引擎的基础快照（毫秒级），返回时概览已是新引擎。
//
// 磁盘占用转异步补齐：本方法在保存请求内执行，不能让 df 扫描（最长 120s）
// 拖住响应 —— 与 WarmStart 的两阶段同理，只是慢阶段改由 goroutine 承担。
// 采集失败不阻断保存（端点刚 Probe 过，多为瞬时抖动），后台下一轮继续重试。
func (s *Service) RefreshAfterEngineSwitch() {
	s.info.mu.Lock()
	s.info.static = nil
	if s.info.collecting {
		// 已有采集在跑（可能是写操作后的异步刷新）：Client 每次现解析端点，
		// 那一轮会自动落到新引擎，不必叠加。
		s.info.mu.Unlock()
		return
	}
	s.info.collecting = true
	s.info.mu.Unlock()
	s.statusMu.Lock()
	s.statusCache = nil
	s.statusMu.Unlock()

	base, err := s.collectBaseInfo(nil, queryTimeout)
	if err != nil {
		logger.Warn(`引擎切换后补采概览失败`, zap.Error(err))
		_, _ = s.flush(nil, err)
		return
	}
	s.publish(base)
	if s.info.collect != nil {
		// 单测注入的采集替身没有「快 / 慢」之分，基础阶段即完整结果，到此收尾。
		s.finishCollecting()
		return
	}
	go s.finishWithDisk(base)
}
