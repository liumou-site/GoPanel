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

// diskRefreshInterval 磁盘占用（`docker system df`）的单独刷新周期。
//
// 基础字段每分钟刷新即可保持新鲜；磁盘扫描要遍历数据根统计层大小，镜像多时
// 单次就要几十秒，扫描期间引擎明显变慢、其它容器请求跟着间歇超时（概览
// 「时不时请求失败」的重要诱因），而磁盘占用本身变化很慢，10 分钟一轮足够。
const diskRefreshInterval = 10 * time.Minute

// coldCollectTimeout 概览冷启动现场补采的预算。
//
// 必须明显小于前端默认等待（30s）：否则前端先放弃，用户只能看到「请求超时」，
// 拿不到后端给的可处置原因。与 waitForInfo 的等待上限同理，只是用在
// 「缓存全冷且没有采集进行」的现场采集路径上 —— 这条路径同样不能把整个
// queryTimeout 花完，否则和前端 30s 打平，引擎稍慢用户就先看到失败。
const coldCollectTimeout = 10 * time.Second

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

	base, err := s.collectBaseInfo(static, coldCollectTimeout)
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

// StartRefreshLoop 启动后台刷新循环（sync.Once，重复调用无副作用）。
//
// 循环起来的第一件事就是 WarmStart：面板启动即把概览抓进缓存，
// 不等到前端打开概览页才去采集。之后分两条节拍：
//   - 每分钟 refreshBase：只采引擎版本 / 计数 / 网络数等轻量字段（毫秒级）；
//   - 每 diskRefreshInterval 一次完整采集：基础字段 + 磁盘占用（system df）。
//
// 磁盘扫描单独降频的原因：它要遍历数据根，镜像多时单次几十秒，扫描期间
// 引擎变慢、用户正在用的容器列表 / 详情会跟着间歇超时；磁盘占用变化慢，
// 基础刷新沿用上一轮占用值即可。
func (s *Service) StartRefreshLoop() {
	s.refreshOnce.Do(func() {
		go func() {
			s.WarmStart()
			baseTicker := time.NewTicker(infoRefreshInterval)
			diskTicker := time.NewTicker(diskRefreshInterval)
			defer baseTicker.Stop()
			defer diskTicker.Stop()
			for {
				select {
				case <-baseTicker.C:
					s.refreshBase()
				case <-diskTicker.C:
					_, _ = s.RefreshInfo()
				}
			}
		}()
	})
}

// refreshBase 分钟级基础刷新：只采轻量字段，磁盘占用沿用上一轮快照。
//
// 采集失败时保留上一份快照（含磁盘占用），下一轮继续重试 —— 引擎偶发繁忙
// 不再把概览打穿成错误或 0。
func (s *Service) refreshBase() {
	s.info.mu.Lock()
	if s.info.collecting {
		s.info.mu.Unlock()
		return
	}
	s.info.collecting = true
	static := s.info.static
	prev := s.info.dynamic
	s.info.mu.Unlock()

	base, err := s.collectBaseInfo(static, queryTimeout)
	if err != nil {
		logger.Warn(`刷新 Docker 概览基础信息失败`, zap.Error(err))
		_, _ = s.flush(nil, err)
		return
	}
	carryDiskUsage(base, prev, true)
	_, _ = s.flush(base, nil)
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
