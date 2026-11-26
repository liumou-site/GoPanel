package container

import "time"

// daemonStatusTTL 守护进程状态缓存时长。
const daemonStatusTTL = time.Minute

// GetDaemonStatus 从缓存读取守护进程配置生效状态（60 秒 TTL）。
//
// 配置页可能多次读取同一状态，引擎 Info 与文件系统探测不必每次请求都跑一遍；
// daemon 重启/配置变更后由 InvalidateStaticInfo 清缓存。
func (s *Service) GetDaemonStatus() *DaemonStatus {
	s.statusMu.Lock()
	if s.statusCache != nil && time.Since(s.statusAt) < daemonStatusTTL {
		out := *s.statusCache
		s.statusMu.Unlock()
		return &out
	}
	s.statusMu.Unlock()
	status := s.collectDaemonStatus()
	s.statusMu.Lock()
	s.statusCache, s.statusAt = status, time.Now()
	s.statusMu.Unlock()
	out := *status
	return &out
}
