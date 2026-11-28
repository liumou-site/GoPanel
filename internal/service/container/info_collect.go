package container

import (
	"fmt"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"go.uber.org/zap"
)

// refreshTwoPhase 一轮两阶段采集：基础快照先发布，慢速磁盘占用后补。
// collecting 标记由调用方置位，本方法负责收尾（无论成败都会清掉）。
func (s *Service) refreshTwoPhase(static *SystemInfo, scene string) {
	base, err := s.collectBaseInfo(static, queryTimeout)
	if err != nil {
		logger.Warn(`采集 Docker 概览基础信息失败`,
			zap.String(`scene`, scene), zap.Error(err))
		// 清标记并保留上一份快照；下一轮刷新继续重试。
		_, _ = s.flush(nil, err)
		return
	}
	// 第一份可用快照立刻进缓存：此时前端 GET 已能拿到数据，不再等采集完成。
	s.publish(base)
	if s.info.collect != nil {
		// 单测注入的采集替身没有「快 / 慢」之分，基础阶段即完整结果，到此收尾。
		s.finishCollecting()
		return
	}
	// 磁盘占用在副本上补齐后覆盖：基础快照已在缓存里被并发读取，
	// 直接原地改字段会与读路径抢同一份结构（数据竞争）。
	cp := *base
	s.fillDiskUsage(&cp)
	if _, ferr := s.flush(&cp, nil); ferr != nil {
		logger.Warn(`补齐 Docker 磁盘占用失败，保留基础快照`,
			zap.String(`scene`, scene), zap.Error(ferr))
	}
}

// finishWithDisk 在副本上补齐磁盘占用后写回缓存（异步补齐路径）。
func (s *Service) finishWithDisk(info *SystemInfo) {
	cp := *info
	s.fillDiskUsage(&cp)
	if _, err := s.flush(&cp, nil); err != nil {
		logger.Warn(`异步补齐 Docker 磁盘占用失败，保留基础快照`, zap.Error(err))
	}
}

// finishCollecting 结束本轮采集、清掉防重入标记（基础阶段即完整结果的路径用）。
func (s *Service) finishCollecting() {
	s.info.mu.Lock()
	s.info.collecting = false
	s.info.mu.Unlock()
}

// waitForInfo 等待正在进行的采集完成（最多 infoWaitTimeout），避免冷启动并发重复采集。
func (s *Service) waitForInfo() (*SystemInfo, error) {
	deadline := time.Now().Add(infoWaitTimeout)
	for time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		s.info.mu.Lock()
		if out := s.info.snapshot(); out != nil {
			s.info.mu.Unlock()
			return out, nil
		}
		busy := s.info.collecting
		s.info.mu.Unlock()
		if !busy {
			break
		}
	}
	return nil, fmt.Errorf(`等待 Docker 概览采集完成超时`)
}

// collectAndFlush 执行一次采集并把结果写入缓存；失败时保留上一份快照。
func (s *Service) collectAndFlush(static *SystemInfo) (*SystemInfo, error) {
	info, err := s.collectInfo(static)
	return s.flush(info, err)
}

// collectBaseInfo 采集基础快照：真实引擎走快速采集（不含磁盘扫描，预算由
// 调用方给出 —— 冷启动补采用 coldCollectTimeout，后台刷新用 queryTimeout），
// 单测注入的替身则直接复用完整采集器。
func (s *Service) collectBaseInfo(static *SystemInfo, budget time.Duration) (*SystemInfo, error) {
	if s.info.collect != nil {
		return s.info.collect(static)
	}
	return s.collectSystemBaseInfo(static, budget)
}

// publish 把一份快照写入动态缓存（collecting 标记保持不变，由调用方收尾）。
// 供预热的两阶段共用：基础快照先可见，完整结果随后覆盖。
func (s *Service) publish(info *SystemInfo) {
	s.info.mu.Lock()
	defer s.info.mu.Unlock()
	s.info.write(info)
}

// write 写入快照与静态字段；调用方需持有 s.info.mu。
