// Package container 概览缓存：静态引擎信息进程内只采集一次，
// 动态计数与磁盘占用由启动预热 + 后台每分钟刷新写入，GET 接口默认只读内存缓存。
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

// infoWaitTimeout 冷启动时请求等待一次采集完成的上限。
//
// 必须明显小于前端默认等待（30s）：否则前端先放弃，用户只能看到「请求超时」，
// 拿不到后端给的可处置原因。启动预热已把首次可用快照的时延压到毫秒级，
// 这条等待路径只在预热尚未发布、需要现场补采时才走到。
const infoWaitTimeout = 20 * time.Second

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

// Info 从内存缓存读取概览（不触发采集）。
//
// 缓存完全冷启动（预热还没发布第一份快照）时，现场只采基础字段就返回，
// 磁盘扫描转后台补齐 —— 请求路径永远不会挂在一轮完整采集上等慢查询。
func (s *Service) Info() (*SystemInfo, error) {
	s.info.mu.Lock()
	if s.info.dynamic != nil {
		out := s.info.snapshot()
		s.info.mu.Unlock()
		return out, nil
	}
	if s.info.collecting {
		s.info.mu.Unlock()
		return s.waitForInfo()
	}
	s.info.collecting = true
	static := s.info.static
	s.info.mu.Unlock()

	base, err := s.collectBaseInfo(static)
	if err != nil {
		_, _ = s.flush(nil, err)
		return nil, err
	}
	s.publish(base)
	if s.info.collect == nil {
		// 真实引擎才需要补慢查询；单测替身的基础阶段即完整结果，直接收尾。
		go s.finishWithDisk(base)
	} else {
		s.finishCollecting()
	}
	s.info.mu.Lock()
	defer s.info.mu.Unlock()
	if out := s.info.snapshot(); out != nil {
		return out, nil
	}
	return nil, fmt.Errorf(`概览快照缺失`)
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

// StartRefreshLoop 启动后台每分钟刷新（sync.Once，重复调用无副作用）。
//
// 循环起来的第一件事就是 WarmStart：面板启动即把概览抓进缓存，
// 不等到前端打开概览页才去采集；后续每分钟刷新一次。
func (s *Service) StartRefreshLoop() {
	s.refreshOnce.Do(func() {
		go func() {
			s.WarmStart()
			ticker := time.NewTicker(infoRefreshInterval)
			defer ticker.Stop()
			for range ticker.C {
				_, _ = s.RefreshInfo()
			}
		}()
	})
}

// WarmStart 启动预热：先发布基础快照，再补齐磁盘占用。
//
// 为什么分两阶段：完整采集里的 `docker system df` 要遍历数据根统计层大小，
// 镜像多的机器单次就要几十秒。若等前端首次 GET 才采集，请求只能挂在
// collecting 标记上空等，超出等待上限就报「等待概览采集完成超时」——
// 这正是「首次打开容器概览超时」的根因。预热先发布引擎版本 / 容器计数 /
// 镜像数 / 网络数（毫秒级），首次访问立即有数，磁盘占用随后在同一轮补齐。
func (s *Service) WarmStart() {
	s.info.mu.Lock()
	if s.info.collecting {
		s.info.mu.Unlock()
		return
	}
	s.info.collecting = true
	static := s.info.static
	s.info.mu.Unlock()
	s.refreshTwoPhase(static, `启动预热`)
}

// refreshTwoPhase 一轮两阶段采集：基础快照先发布，慢速磁盘占用后补。
// collecting 标记由调用方置位，本方法负责收尾（无论成败都会清掉）。
func (s *Service) refreshTwoPhase(static *SystemInfo, scene string) {
	base, err := s.collectBaseInfo(static)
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

// collectBaseInfo 采集基础快照：真实引擎走快速采集（不含磁盘扫描），
// 单测注入的替身则直接复用完整采集器。
func (s *Service) collectBaseInfo(static *SystemInfo) (*SystemInfo, error) {
	if s.info.collect != nil {
		return s.info.collect(static)
	}
	return s.collectSystemBaseInfo(static)
}

// publish 把一份快照写入动态缓存（collecting 标记保持不变，由调用方收尾）。
// 供预热的两阶段共用：基础快照先可见，完整结果随后覆盖。
func (s *Service) publish(info *SystemInfo) {
	s.info.mu.Lock()
	defer s.info.mu.Unlock()
	s.info.write(info)
}

// write 写入快照与静态字段；调用方需持有 s.info.mu。
func (c *infoCache) write(info *SystemInfo) {
	if info == nil {
		return
	}
	if c.static == nil {
		c.static = staticFields(info)
	}
	c.dynamic = info
	c.dynamicAt = time.Now()
}

// snapshot 返回当前动态快照的副本（含采集时间），无快照时返回 nil。
// 调用方需持有 s.info.mu。
func (c *infoCache) snapshot() *SystemInfo {
	if c.dynamic == nil {
		return nil
	}
	out := *c.dynamic
	out.CollectedAt = c.dynamicAt.UnixMilli()
	return &out
}

// flush 把采集结果写入缓存并返回当前可用快照（无论成败都会清 collecting 标记）。
func (s *Service) flush(info *SystemInfo, err error) (*SystemInfo, error) {
	s.info.mu.Lock()
	defer s.info.mu.Unlock()
	s.info.collecting = false
	if err == nil {
		s.info.write(info)
	}
	if out := s.info.snapshot(); out != nil {
		return out, nil
	}
	return nil, err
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
