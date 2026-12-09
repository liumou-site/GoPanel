// metric.go 节点性能采样、历史聚合与保留清理。
//
// 数据流：周期任务（或手动检查）→ 拉节点 /api/agent/metrics → 扁平化落库
// → 历史查询按区间分桶聚合 → 前端画曲线。
//
// 保留策略见 model/hostnode.Metric.go（60 秒 × 7 天 ≈ 每节点 1 万行）。
package hostnode

import (
	"sort"
	"strings"
	"time"

	"go.uber.org/zap"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"
	sysinfosvc "cnb.cool/liumou178/GoPanel/internal/service/sysinfo"
)

// Collect 拉取一次节点指标并落库。
func (s *Service) Collect(node *hostnodedata.HostNode) error {
	metrics, err := s.fetchMetrics(node)
	if err != nil {
		return err
	}
	return s.repo.SaveMetrics([]*hostnodedata.NodeMetric{metricRow(node.Uuid, metrics)})
}

// SampleAsync 异步补采一次（手动「检查」后调用）。
//
// 异步的原因：采样要额外一次节点 HTTP 往返，不该让「检查」按钮的响应等它。
// 失败只落 debug——补采只是让曲线立刻有点可看，失败也不影响探测结论，
// 周期采样下一轮会自己补上；但完全不记会让「曲线一直缺一段」无从解释。
func (s *Service) SampleAsync(uuid string) {
	node, err := s.loadEntity(uuid)
	if err != nil {
		logger.Debug(`节点指标补采跳过：节点记录不可读`,
			zap.String(`node_uuid`, uuid), zap.Error(err))
		return
	}
	go func() {
		if err := s.Collect(node); err != nil {
			logger.Debug(`节点指标补采失败，等待下一轮周期采样`,
				zap.String(`node_uuid`, node.Uuid),
				zap.String(`node_name`, node.Name),
				zap.Error(err))
		}
	}()
}

// SampleAll 采样全部节点并批量落库（周期任务调用）。
//
// 只采「本轮探到在线」的节点：离线节点每次都要白等满一次超时，
// 而且会把全 0 样本写进历史曲线，把真实的低谷与「节点不在线」混为一谈。
func (s *Service) SampleAll() {
	if s.repo.Ready() != nil {
		return
	}
	nodes, _, err := s.repo.List(&hostnodedata.QueryRequest{Size: -1})
	if err != nil {
		logger.Error(`节点指标采样失败：读取节点列表出错`, zap.Error(err))
		return
	}
	rows := make([]*hostnodedata.NodeMetric, 0, len(nodes))
	failed := make([]string, 0)
	for _, node := range nodes {
		if strings.Compare(node.Status, hostnodedata.StatusOnline) != 0 {
			continue
		}
		metrics, err := s.fetchMetrics(node)
		if err != nil {
			failed = append(failed, node.Name)
			continue // 单节点失败不影响其它节点
		}
		rows = append(rows, metricRow(node.Uuid, metrics))
	}
	if len(failed) > 0 {
		// 汇总成一行：逐个节点刷屏没有意义，关键是知道「哪些节点状态是在线、
		// 却拉不到指标」——典型原因是节点侧 agent 版本过旧或该端点被拦
		logger.Warn(`部分在线节点指标采集失败`,
			zap.Int(`failed`, len(failed)),
			zap.Strings(`nodes`, failed))
	}
	if err := s.repo.SaveMetrics(rows); err != nil {
		logger.Error(`节点指标落库失败`,
			zap.Int(`rows`, len(rows)), zap.Error(err))
		return
	}
	s.purgeMetrics()
}

// History 查询节点历史指标序列（按区间分桶聚合）。
func (s *Service) History(uuid, rangeKey string) (*hostnodedata.MetricSeries, error) {
	key, span, ok := hostnodedata.ParseMetricRange(rangeKey)
	if !ok {
		return nil, berrors.ErrInvalidInput
	}
	// 节点必须存在：对不存在的 UUID 聚合出一堆空点，前端只会看到一张空图
	if _, err := s.loadEntity(uuid); err != nil {
		return nil, err
	}
	now := time.Now()
	to := uint(now.Unix())              // #nosec G115 -- 指标计数器取值域远小于位宽，有意转换
	from := uint(now.Add(-span).Unix()) // #nosec G115 -- 指标计数器取值域远小于位宽，有意转换
	rows, err := s.repo.ListMetrics(uuid, from, to)
	if err != nil {
		return nil, err
	}
	points, width := aggregateMetrics(rows, from, to)
	return &hostnodedata.MetricSeries{
		Uuid:         uuid,
		Range:        key,
		From:         int64(from), // #nosec G115 -- 指标计数器取值域远小于位宽，有意转换
		To:           int64(to),   // #nosec G115 -- 指标计数器取值域远小于位宽，有意转换
		IntervalSec:  width,
		SampleCount:  int64(len(rows)),
		RetentionSec: int64(hostnodedata.MetricRetention().Seconds()),
		Points:       points,
	}, nil
}

// purgeMetrics 清理超出保留窗口的样本（按 purgeInterval 节流）。
func (s *Service) purgeMetrics() {
	s.purgeMu.Lock()
	defer s.purgeMu.Unlock()
	now := time.Now()
	if !s.lastPurge.IsZero() && now.Sub(s.lastPurge) < purgeInterval {
		return
	}
	s.lastPurge = now
	before := uint(now.Add(-hostnodedata.MetricRetention()).Unix()) // #nosec G115 -- 指标计数器取值域远小于位宽，有意转换
	if removed, err := s.repo.DeleteMetricsBefore(before); err != nil {
		// 清理失败不致命（旧样本留着只是占磁盘），但连续失败会把库撑大，
		// 必须留下痕迹供事后判断「历史表为什么一直在涨」
		logger.Warn(`历史指标清理失败`,
			zap.Int64(`removed`, removed), zap.Uint(`before`, before), zap.Error(err))
	}
}

// metricRow 把采集结果扁平化成时序样本行。
func metricRow(uuid string, m *sysinfosvc.Metrics) *hostnodedata.NodeMetric {
	return &hostnodedata.NodeMetric{
		NodeUuid:    uuid,
		CollectedAt: uint(time.Now().Unix()), // #nosec G115 -- 指标计数器取值域远小于位宽，有意转换
		Load1Pct:    m.Load1Pct,
		Load5Pct:    m.Load5Pct,
		Load15Pct:   m.Load15Pct,
		CPUPercent:  percentOf(m.CPU),
		MemTotal:    m.Memory.Total,
		MemUsed:     m.Memory.Used,
		MemPercent:  usagePercent(m.Memory),
		SwapPercent: usagePercent(m.Swap),
		DiskTotal:   m.DiskTotal.Total,
		DiskUsed:    m.DiskTotal.Used,
		DiskPercent: usagePercent(m.DiskTotal),
		NetReceived: m.NetReceived,
		NetSent:     m.NetSent,
		Processes:   m.Processes,
	}
}

// percentOf 取百分比指标；采集不可用时记 0（该字段在曲线上呈现为 0）。
func percentOf(p sysinfosvc.Percent) float64 {
	if !p.Available {
		return 0
	}
	return p.Percent
}

// usagePercent 取容量型指标的使用率；采集不可用时记 0。
func usagePercent(u sysinfosvc.Usage) float64 {
	if !u.Available {
		return 0
	}
	return u.Percent
}

// metricBucket 聚合中间态：累加待求均值的字段，并记录桶内最后一个累计计数器。
type metricBucket struct {
	start  int64   // 桶起始时间（Unix 秒）
	count  int     // 桶内样本数
	cpu    float64 // CPU 使用率累加
	mem    float64 // 内存使用率累加
	disk   float64 // 磁盘使用率累加
	load   float64 // 1 分钟负载百分比累加
	lastAt int64   // 桶内最后一个样本的时间
	lastRx uint64  // 桶内最后一个样本的累计接收字节
	lastTx uint64  // 桶内最后一个样本的累计发送字节
}

// aggregateMetrics 按等宽时间桶聚合样本，并差分出网络速率。
//
// 分桶的必要性：7 天 ≈ 1 万个点，原样返回既超出图表的可读范围，
// 也让无用精度占满带宽。按 MetricBuckets 等分后每桶取均值。
//
// 网络速率用相邻桶的**末尾累计值差分**而不是桶内差分：1 小时区间
// 每个桶里只有一个样本，桶内差分恒为 0，会让速率曲线整条消失。
func aggregateMetrics(rows []*hostnodedata.NodeMetric, from, to uint) ([]hostnodedata.MetricPoint, int64) {
	width := bucketWidth(int64(to) - int64(from)) // #nosec G115 -- 指标计数器取值域远小于位宽，有意转换
	if len(rows) == 0 {
		return []hostnodedata.MetricPoint{}, width
	}
	buckets := map[int64]*metricBucket{}
	keys := make([]int64, 0, len(rows))
	for _, row := range rows {
		at := int64(row.CollectedAt)      // #nosec G115 -- 指标计数器取值域远小于位宽，有意转换
		key := (at - int64(from)) / width // #nosec G115 -- 指标计数器取值域远小于位宽，有意转换
		bucket := buckets[key]
		if bucket == nil {
			bucket = &metricBucket{start: int64(from) + key*width} // #nosec G115 -- 指标计数器取值域远小于位宽，有意转换
			buckets[key] = bucket
			keys = append(keys, key)
		}
		bucket.count++
		bucket.cpu += row.CPUPercent
		bucket.mem += row.MemPercent
		bucket.disk += row.DiskPercent
		bucket.load += row.Load1Pct
		bucket.lastAt = at
		bucket.lastRx = row.NetReceived
		bucket.lastTx = row.NetSent
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })

	points := make([]hostnodedata.MetricPoint, 0, len(keys))
	var prev *metricBucket
	for _, key := range keys {
		bucket, exists := buckets[key]
		if !exists || bucket == nil {
			continue
		}
		count := float64(bucket.count)
		// 桶中心即曲线点的时间；夹到查询窗口内——否则最后一个桶的中心可能
		// 越过 to（样本时间恰好落在右边界时），横轴最后一格会出现「未来时间」
		at := bucket.start + width/2
		if at > int64(to) { // #nosec G115 -- 指标计数器取值域远小于位宽，有意转换
			at = int64(to) // #nosec G115 -- 指标计数器取值域远小于位宽，有意转换
		}
		point := hostnodedata.MetricPoint{
			At:          at,
			CPUPercent:  bucket.cpu / count,
			MemPercent:  bucket.mem / count,
			DiskPercent: bucket.disk / count,
			Load1Pct:    bucket.load / count,
		}
		if prev != nil && bucket.lastAt > prev.lastAt {
			span := float64(bucket.lastAt - prev.lastAt)
			// 计数器回绕（节点重启）时不产出负速率，按 0 处理
			if bucket.lastRx >= prev.lastRx {
				point.NetRxRate = float64(bucket.lastRx-prev.lastRx) / span
			}
			if bucket.lastTx >= prev.lastTx {
				point.NetTxRate = float64(bucket.lastTx-prev.lastTx) / span
			}
		}
		points = append(points, point)
		prev = bucket
	}
	return points, width
}

// bucketWidth 取桶宽：不小于一个采样间隔，且为采样间隔的整数倍。
//
// 取整数倍的原因：桶宽不是采样间隔的整数倍时，同一个采样点会跨桶分布，
// 导致相邻桶样本数在 1 与 2 之间抖动、均值权重不均；
// 同时保证桶数不超过 MetricBuckets。
func bucketWidth(span int64) int64 {
	step := int64(hostnodedata.MetricIntervalSec)
	if span <= 0 {
		return step
	}
	width := span / int64(hostnodedata.MetricBuckets)
	if width < step {
		return step
	}
	return ((width + step - 1) / step) * step
}
