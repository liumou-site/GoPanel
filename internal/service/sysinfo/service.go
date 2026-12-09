package sysinfo

import (
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Service 宿主信息采集服务（单例使用，见 SysInfoSvc）。
//
// 指标类数据带短时缓存：仪表盘可能被多人同时打开或定时轮询，
// 缓存可避免每次请求都读取 /proc 并等待 CPU 采样间隔。
type Service struct {
	mutex       sync.Mutex    // 指标与端口缓存锁
	envMu       sync.Mutex    // 环境信息缓存锁（独立，避免阻塞指标采集）
	environment *Environment  // 缓存的运行环境信息（进程生命周期内基本不变）
	cached      *Metrics      // 最近一次采集的指标
	cachedAt    time.Time     // 指标缓存时间
	ports       *PortOverview // 最近一次采集的端口列表
	portsAt     time.Time     // 端口缓存时间

	tempsMu         sync.Mutex           // 温度缓存锁（独立，避免阻塞指标采集）
	temps           *Temps               // 最近一次采集的温度
	tempsAt         time.Time            // 温度缓存时间
	smartMu         sync.Mutex           // smartctl 缓存锁
	smartCache      map[string]*DiskTemp // smartctl 磁盘温度缓存（按设备名）
	smartAt         time.Time            // smartctl 缓存时间
	smartRefreshing bool                 // smartctl 后台刷新进行中标记

	netMu      sync.Mutex                    // 网络速率基线锁（独立，不占指标缓存锁）
	netSamples []netCounterSample            // 汇总累计收发计数快照（由旧到新）
	nicSamples map[string][]netCounterSample // 各网卡累计计数快照（按网卡名）
}

// SysInfoSvc 单例
var SysInfoSvc = &Service{}

// processStart 进程启动时间（用于展示面板运行时长）
var processStart = time.Now()

// cacheTTL 指标缓存时长
const cacheTTL = 2 * time.Second

// portsCacheTTL 端口列表缓存时长（采集需遍历 /proc 下全部进程，开销高于指标类数据）
const portsCacheTTL = 5 * time.Second

// Environment 返回宿主机运行环境信息。
// 静态字段（发行版 / CPU / 主机名 / 网卡等）进程生命周期内永久缓存；
// 开机时长与面板运行时长是时间派生值，每次访问现算——此前的实现把
// 两者一并冻结在首次请求时刻，面板运行时长恒显示「0 分」（2026-10-06 修正）。
// 返回缓存的结构体拷贝，避免向调用方暴露会被并发改写的共享指针。
func (s *Service) Environment() *Environment {
	s.envMu.Lock()
	defer s.envMu.Unlock()
	if s.environment == nil {
		s.environment = s.collectEnvironment()
	}
	env := *s.environment
	if env.BootTime > 0 {
		env.Uptime = int64(time.Since(time.Unix(env.BootTime, 0)).Seconds())
	}
	env.ProcUptime = int64(time.Since(processStart).Seconds())
	return &env
}

// Metrics 返回实时性能指标（带短时缓存）
func (s *Service) Metrics() *Metrics {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.cached != nil && time.Since(s.cachedAt) < cacheTTL {
		return s.cached
	}
	metrics := s.collectMetrics()
	s.cached = metrics
	s.cachedAt = time.Now()
	// 返回副本：每次采集都在新结构体上算速率，共享同一指针会让调用方看到被改写的旧值
	out := *metrics
	return &out
}

// Overview 返回环境信息 + 实时指标
func (s *Service) Overview() *Overview {
	return &Overview{Environment: s.Environment(), Metrics: s.Metrics()}
}

// Ports 返回主机监听端口列表（端口号 / 协议 / 监听地址 / 关联进程，带短时缓存）
func (s *Service) Ports() *PortOverview {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.ports != nil && time.Since(s.portsAt) < portsCacheTTL {
		return s.ports
	}
	overview := collectPorts()
	fillPortStats(overview)
	s.ports = overview
	s.portsAt = time.Now()
	return overview
}

// PortsOverview 按协议与关键字筛选端口（筛选在采集结果之上进行，缓存仍然生效）
func (s *Service) PortsOverview(protocol, keyword string) *PortOverview {
	all := s.Ports()
	protocol = strings.ToLower(strings.TrimSpace(protocol))
	keyword = strings.ToLower(strings.TrimSpace(keyword))
	list := make([]Port, 0, len(all.List))
	for _, item := range all.List {
		if strings.Compare(protocol, ``) != 0 && strings.Compare(protocol, `all`) != 0 && !matchProtocol(item, protocol) {
			continue
		}
		if strings.Compare(keyword, ``) != 0 && !matchPortKeyword(item, keyword) {
			continue
		}
		list = append(list, item)
	}
	filtered := &PortOverview{
		List:      list,
		Total:     len(list),
		Protocols: countProtocols(list),
		Stats:     buildPortStats(list, all.Stats.Collected),
	}
	return filtered
}

// fillPortStats 填充采集结果的统计与协议分布
func fillPortStats(overview *PortOverview) {
	overview.Protocols = countProtocols(overview.List)
	overview.Stats = buildPortStats(overview.List, time.Now().UnixMilli())
}

// countProtocols 统计各协议的监听项数量（固定返回四类协议，便于前端展示）
func countProtocols(list []Port) map[string]int {
	counts := map[string]int{
		ProtocolTCP:  0,
		ProtocolTCP6: 0,
		ProtocolUDP:  0,
		ProtocolUDP6: 0,
	}
	for _, item := range list {
		counts[item.Protocol]++
	}
	return counts
}

// buildPortStats 汇总端口统计
func buildPortStats(list []Port, collectedAt int64) *PortStats {
	stats := &PortStats{Collected: collectedAt}
	for _, item := range list {
		switch item.Protocol {
		case ProtocolTCP, ProtocolTCP6:
			stats.TCP++
		case ProtocolUDP, ProtocolUDP6:
			stats.UDP++
		}
		if strings.Compare(item.Family, FamilyIPv6) == 0 {
			stats.IPv6++
		} else {
			stats.IPv4++
		}
		if len(item.Processes) > 0 {
			stats.Known++
		} else {
			stats.Unknown++
		}
	}
	return stats
}

// matchProtocol 协议筛选：tcp / udp 同时匹配对应的 IPv4 与 IPv6 监听项
func matchProtocol(item Port, protocol string) bool {
	if strings.Compare(item.Protocol, protocol) == 0 {
		return true
	}
	switch protocol {
	case ProtocolTCP, ProtocolUDP:
		return strings.Compare(strings.TrimSuffix(item.Protocol, `6`), protocol) == 0
	}
	return false
}

// matchPortKeyword 关键字匹配：端口号 / 协议 / 监听地址 / 进程号 / 进程名 / 进程路径
func matchPortKeyword(item Port, keyword string) bool {
	fields := []string{
		strconv.Itoa(item.Port),
		item.Protocol,
		item.Address,
	}
	for _, proc := range item.Processes {
		fields = append(fields,
			strconv.Itoa(proc.PID),
			proc.Name,
			proc.Path,
			proc.Command,
		)
	}
	for _, field := range fields {
		if strings.Contains(strings.ToLower(field), strings.ToLower(keyword)) {
			return true
		}
	}
	return false
}

// collectMetrics 逐项采集指标（单项失败不影响其它指标）
func (s *Service) collectMetrics() *Metrics {
	m := &Metrics{CollectedAt: time.Now().UnixMilli(), GPUs: []GPU{}}
	collectLoad(m)
	collectCPU(m)
	collectMemory(m)
	collectDisks(m)
	s.collectNetwork(m)
	collectGPU(m)
	m.Temps = s.collectTemps()
	m.Warnings = ensureStrings(m.Warnings)
	return m
}

// osReadDir 目录读取（抽离便于测试替换）
var osReadDir = os.ReadDir

// Invalidate 清空指标与端口缓存（测试或需要强制刷新时调用）
func (s *Service) Invalidate() {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.cached = nil
	s.ports = nil
	s.netMu.Lock()
	s.netSamples = nil
	s.nicSamples = nil
	s.netMu.Unlock()
	s.tempsMu.Lock()
	s.temps = nil
	s.tempsMu.Unlock()
}
