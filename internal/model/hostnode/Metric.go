// Metric.go 节点性能采样实体与历史查询视图。
//
// 领域说明：主节点按固定周期向受管节点拉一次实时指标（/api/agent/metrics），
// 扁平化后落库成时序样本；历史曲线查询时按区间分桶聚合，避免把上万行原样吐给前端。
//
// 为什么在主节点存而不是节点自己存：节点可能随时离线、重装或换机，
// 「谁管我」的那一侧才是监控数据的归属方；且历史查询会跨节点对比，
// 统一存放在主节点只需一次查询。
package hostnode

import (
	"strings"
	"time"
)

// 采样与保留策略（主节点侧）。
const (
	// MetricIntervalSec 采样间隔（秒），与节点状态监控周期一致。
	MetricIntervalSec = 60
	// MetricRetentionHours 样本保留窗口（小时）。
	//
	// 60 秒 × 7 天 ≈ 每节点 1 万行，SQLite / MySQL 都无压力；
	// 超过窗口的样本由采样循环定期清理。
	MetricRetentionHours = 24 * 7
	// MetricBuckets 历史曲线的目标点数：查询结果按区间等分聚合成不超过该数量的点。
	MetricBuckets = 240
)

// NodeMetric 节点性能样本（表 node_metric）。
//
// 字段刻意扁平化：时序数据不做嵌套，便于分桶聚合与跨节点对比。
type NodeMetric struct {
	Id          uint    `gorm:"primaryKey;column:id" json:"id" xml:"id"`                                                               // 主键ID
	NodeUuid    string  `gorm:"column:node_uuid;size:36;index:idx_node_metric_uuid_time,priority:1" json:"node_uuid" xml:"node_uuid"`  // 节点 UUID
	CollectedAt uint    `gorm:"column:collected_at;index:idx_node_metric_uuid_time,priority:2" json:"collected_at" xml:"collected_at"` // 采样时间（Unix 秒）
	Load1Pct    float64 `gorm:"column:load1_pct" json:"load1_pct" xml:"load1_pct"`                                                     // 1 分钟负载百分比
	Load5Pct    float64 `gorm:"column:load5_pct" json:"load5_pct" xml:"load5_pct"`                                                     // 5 分钟负载百分比
	Load15Pct   float64 `gorm:"column:load15_pct" json:"load15_pct" xml:"load15_pct"`                                                  // 15 分钟负载百分比
	CPUPercent  float64 `gorm:"column:cpu_percent" json:"cpu_percent" xml:"cpu_percent"`                                               // CPU 使用率（0-100）
	MemTotal    uint64  `gorm:"column:mem_total" json:"mem_total" xml:"mem_total"`                                                     // 内存总量（字节）
	MemUsed     uint64  `gorm:"column:mem_used" json:"mem_used" xml:"mem_used"`                                                        // 内存已用（字节）
	MemPercent  float64 `gorm:"column:mem_percent" json:"mem_percent" xml:"mem_percent"`                                               // 内存使用率（0-100）
	SwapPercent float64 `gorm:"column:swap_percent" json:"swap_percent" xml:"swap_percent"`                                            // 交换分区使用率（0-100）
	DiskTotal   uint64  `gorm:"column:disk_total" json:"disk_total" xml:"disk_total"`                                                  // 本地磁盘总量（字节）
	DiskUsed    uint64  `gorm:"column:disk_used" json:"disk_used" xml:"disk_used"`                                                     // 本地磁盘已用（字节）
	DiskPercent float64 `gorm:"column:disk_percent" json:"disk_percent" xml:"disk_percent"`                                            // 磁盘使用率（0-100）
	NetReceived uint64  `gorm:"column:net_received" json:"net_received" xml:"net_received"`                                            // 累计接收字节（速率由相邻样本差分得出）
	NetSent     uint64  `gorm:"column:net_sent" json:"net_sent" xml:"net_sent"`                                                        // 累计发送字节
	Processes   int     `gorm:"column:processes" json:"processes" xml:"processes"`                                                     // 进程总数
	Created     uint    `gorm:"column:created" json:"created" xml:"created"`                                                           // 入库时间（Unix 秒）
}

// TableName 表名
func (NodeMetric) TableName() string { return `node_metric` }

// MetricPoint 历史曲线上的一个点（已按区间分桶聚合）。
type MetricPoint struct {
	At          int64   `json:"at"`           // 桶中心时间（Unix 秒）
	CPUPercent  float64 `json:"cpu_percent"`  // CPU 使用率均值
	MemPercent  float64 `json:"mem_percent"`  // 内存使用率均值
	DiskPercent float64 `json:"disk_percent"` // 磁盘使用率均值
	Load1Pct    float64 `json:"load1_pct"`    // 1 分钟负载百分比均值
	NetRxRate   float64 `json:"net_rx_rate"`  // 接收速率（字节/秒，相邻桶差分）
	NetTxRate   float64 `json:"net_tx_rate"`  // 发送速率（字节/秒）
}

// MetricSeries 节点历史指标序列（查询结果）。
type MetricSeries struct {
	Uuid         string        `json:"uuid"`          // 节点 UUID
	Range        string        `json:"range"`         // 归一化后的区间标识
	From         int64         `json:"from"`          // 查询起点（Unix 秒）
	To           int64         `json:"to"`            // 查询终点（Unix 秒）
	IntervalSec  int64         `json:"interval_sec"`  // 分桶宽度（秒）
	SampleCount  int64         `json:"sample_count"`  // 区间内原始样本数
	RetentionSec int64         `json:"retention_sec"` // 保留窗口（秒）
	Points       []MetricPoint `json:"points"`        // 聚合后的曲线点
}

// 历史查询支持的时间区间标识。
const (
	MetricRange1h  = `1h`
	MetricRange6h  = `6h`
	MetricRange24h = `24h`
	MetricRange7d  = `7d`
)

// metricRanges 区间标识 → 时长；也是合法取值的白名单。
var metricRanges = map[string]time.Duration{
	MetricRange1h:  time.Hour,
	MetricRange6h:  6 * time.Hour,
	MetricRange24h: 24 * time.Hour,
	MetricRange7d:  7 * 24 * time.Hour,
}

// DefaultMetricRange 缺省区间（前端首次打开监控抽屉时用）。
const DefaultMetricRange = MetricRange1h

// ParseMetricRange 解析区间标识；空值取缺省，非法值返回 false。
//
// 不做「非法即回退缺省」的静默处理：区间决定了返回的数据量与分桶宽度，
// 静默换一个区间会让前端图表的横轴与用户选择的标签对不上。
func ParseMetricRange(value string) (string, time.Duration, bool) {
	key := strings.ToLower(strings.TrimSpace(value))
	if strings.Compare(key, ``) == 0 {
		key = DefaultMetricRange
	}
	duration, ok := metricRanges[key]
	return key, duration, ok
}

// MetricRetention 保留窗口时长。
func MetricRetention() time.Duration { return MetricRetentionHours * time.Hour }
