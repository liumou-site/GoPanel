// Package container 概览缓存：静态引擎信息进程内只采集一次，
// 动态计数与磁盘占用由后台每分钟刷新，GET 接口只读内存缓存。
package container

import (
	"fmt"
	"sync"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// infoRefreshInterval 动态数据后台刷新周期。
const infoRefreshInterval = time.Minute

// infoCache 概览双层缓存（静态快照 + 动态快照）。
type infoCache struct {
	mu         sync.Mutex
	static     *SystemInfo // 引擎元信息，进程内只采集一次
	dynamic    *SystemInfo // 计数与磁盘占用，每分钟刷新
	dynamicAt  time.Time
	collecting bool // 防重入：同一时刻只允许一次采集
	// collect 采集实现；默认走真实 Docker SDK，单测注入替身避免依赖引擎。
	collect func(*SystemInfo) (*SystemInfo, error)
}

// Info 从内存缓存读取概览（不触发采集）。缓存冷启动时同步采集一次兜底。
func (s *Service) Info() (*SystemInfo, error) {
	s.info.mu.Lock()
	if s.info.dynamic != nil {
		out := *s.info.dynamic
		at := s.info.dynamicAt
		s.info.mu.Unlock()
		out.CollectedAt = at.UnixMilli()
		return &out, nil
	}
	if s.info.collecting {
		s.info.mu.Unlock()
		return s.waitForInfo()
	}
	s.info.collecting = true
	static := s.info.static
	s.info.mu.Unlock()
	return s.collectAndFlush(static)
}

// RefreshInfo 显式同步采集一次并更新缓存（用户点击刷新时调用）。
func (s *Service) RefreshInfo() (*SystemInfo, error) {
	s.info.mu.Lock()
	if s.info.collecting {
		s.info.mu.Unlock()
		return s.waitForInfo()
	}
	s.info.collecting = true
	static := s.info.static
	s.info.mu.Unlock()
	return s.collectAndFlush(static)
}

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
		go s.flushWithoutWait(static)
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

// StartRefreshLoop 启动后台每分钟刷新（sync.Once，重复调用无副作用）。
func (s *Service) StartRefreshLoop() {
	s.refreshOnce.Do(func() {
		go func() {
			_, _ = s.RefreshInfo()
			ticker := time.NewTicker(infoRefreshInterval)
			defer ticker.Stop()
			for range ticker.C {
				_, _ = s.RefreshInfo()
			}
		}()
	})
}

// waitForInfo 等待正在进行的采集完成（最多 queryTimeout），避免冷启动并发重复采集。
func (s *Service) waitForInfo() (*SystemInfo, error) {
	deadline := time.Now().Add(queryTimeout)
	for time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		s.info.mu.Lock()
		if s.info.dynamic != nil {
			out := *s.info.dynamic
			at := s.info.dynamicAt
			s.info.mu.Unlock()
			out.CollectedAt = at.UnixMilli()
			return &out, nil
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

// flushWithoutWait 供 InvalidateInfo 异步调用（collecting 标记已由调用方置位）。
func (s *Service) flushWithoutWait(static *SystemInfo) {
	info, err := s.collectInfo(static)
	if _, err = s.flush(info, err); err != nil {
		logger.Warn(`刷新 Docker 概览缓存失败，保留上一份数据`, zap.Error(err))
	}
}

// flush 把采集结果写入缓存并返回当前可用快照。
func (s *Service) flush(info *SystemInfo, err error) (*SystemInfo, error) {
	s.info.mu.Lock()
	defer s.info.mu.Unlock()
	s.info.collecting = false
	if err == nil {
		if s.info.static == nil && info != nil {
			s.info.static = staticFields(info)
		}
		s.info.dynamic = info
		s.info.dynamicAt = time.Now()
	}
	if s.info.dynamic == nil {
		return nil, err
	}
	out := *s.info.dynamic
	out.CollectedAt = s.info.dynamicAt.UnixMilli()
	return &out, nil
}

// collectInfo 执行一次采集：默认走 Docker SDK，单测可注入替身。
func (s *Service) collectInfo(static *SystemInfo) (*SystemInfo, error) {
	if s.info.collect != nil {
		return s.info.collect(static)
	}
	return s.collectSystemInfo(static)
}

// staticFields 从一次采集结果中抽取引擎静态字段。
func staticFields(info *SystemInfo) *SystemInfo {
	return &SystemInfo{
		Version: info.Version, APIVersion: info.APIVersion,
		OS: info.OS, Arch: info.Arch,
		CgroupDriver: info.CgroupDriver, DockerRootDir: info.DockerRootDir,
		StorageDriver: info.StorageDriver,
	}
}
