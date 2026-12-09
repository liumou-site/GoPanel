package sysinfo

import (
	"strings"
	"time"
)

// 网速差值窗口。
//
// 网速只能靠「两次累计计数之差」得到，差值间隔太短会被噪声放大。服务端每次
// 推送 / 请求都会采集一次指标，间隔通常只有 1 秒甚至更短（多人同时打开
// 仪表盘时更密），因此差值不按「上一次采集」算，而是固定向更早的基线看：
// 基线不足 minNetRateWindow 就往前翻已归档的累计快照。
const (
	// minNetRateWindow 差值间隔下限（须小于推送间隔，否则永远发不出速率）
	minNetRateWindow = 500 * time.Millisecond
	// maxNetRateWindow 差值间隔上限（超出即改用最近一份快照作基线）
	maxNetRateWindow = 10 * time.Second
	// netRateSnapshots 累计计数快照的归档容量（覆盖 maxNetRateWindow 内的采样）
	netRateSnapshots = 32
	// nicSampleEntries 单网卡基线表的条目上限；超过后清理长时间未出现的网卡
	nicSampleEntries = 256
	// nicSampleStale 网卡基线过期时间（网卡热插拔 / 容器 veth 消失后回收）
	nicSampleStale = 10 * time.Minute
)

// netCounterSample 累计收发计数的时刻快照（速率差值的基线）
type netCounterSample struct {
	at       time.Time // 采集时刻
	received uint64    // 累计接收字节（不含回环）
	sent     uint64    // 累计发送字节（不含回环）
}

// netCounter 单块网卡的一次累计计数采样。
type netCounter struct {
	name     string // 网卡名
	received uint64 // 累计接收字节
	sent     uint64 // 累计发送字节
}

// collectNetwork 采集网络累计流量、实时网速与进程数（取仪表盘展示所需的汇总值）。
// 同时为每块非回环网卡生成独立指标，供前端切换查看。
func (s *Service) collectNetwork(m *Metrics) {
	counters := netCounters()
	var received, sent uint64
	for _, c := range counters {
		received += c.received
		sent += c.sent
	}
	m.NetReceived = received
	m.NetSent = sent
	m.Processes = processCount()
	s.applyNetRate(m, received, sent)
	s.collectNICMetrics(m, counters)
	// 归档本次汇总累计计数：本轮速率的基线留给后续采集复用
	s.netMu.Lock()
	s.netSamples = appendNetSample(s.netSamples, netCounterSample{
		at:       time.UnixMilli(m.CollectedAt),
		received: received,
		sent:     sent,
	})
	s.netMu.Unlock()
}

// collectNICMetrics 为每块网卡计算累计流量与独立速率，并归档各自的基线。
func (s *Service) collectNICMetrics(m *Metrics, counters []netCounter) {
	now := time.UnixMilli(m.CollectedAt)
	m.NICs = make([]NICMetrics, 0, len(counters))
	s.netMu.Lock()
	defer s.netMu.Unlock()
	if s.nicSamples == nil {
		s.nicSamples = make(map[string][]netCounterSample)
	}
	for _, c := range counters {
		samples := s.nicSamples[c.name]
		down, up := netRatesFromSamples(samples, now, c.received, c.sent)
		m.NICs = append(m.NICs, NICMetrics{
			NIC:      c.name,
			Virtual:  isVirtualNIC(c.name),
			Received: c.received,
			Sent:     c.sent,
			Down:     down,
			Up:       up,
		})
		s.nicSamples[c.name] = appendNetSample(samples, netCounterSample{
			at:       now,
			received: c.received,
			sent:     c.sent,
		})
	}
	s.pruneNICSamples(now)
}

// pruneNICSamples 清理已消失网卡的旧基线，避免容器 veth 频繁创建删除导致 map 膨胀。
func (s *Service) pruneNICSamples(now time.Time) {
	if len(s.nicSamples) <= nicSampleEntries {
		return
	}
	for name, samples := range s.nicSamples {
		if len(samples) == 0 || now.Sub(samples[len(samples)-1].at) > nicSampleStale {
			delete(s.nicSamples, name)
		}
	}
}

// applyNetRate 以合适间隔的历史快照为基线，算出本次的上传 / 下载速率（字节/秒）。
// 基线读数比本次更大（网卡热插拔 / 计数回退）时按 0 处理，不给出负数噪声。
func (s *Service) applyNetRate(m *Metrics, received, sent uint64) {
	now := time.UnixMilli(m.CollectedAt)
	s.netMu.Lock()
	down, up := netRatesFromSamples(s.netSamples, now, received, sent)
	s.netMu.Unlock()
	m.NetDown = down
	m.NetUp = up
}

// netRatesFromSamples 从历史快照中取窗口内最早的一份作为基线，计算速率。
func netRatesFromSamples(samples []netCounterSample, now time.Time, received, sent uint64) (float64, float64) {
	var base netCounterSample
	ok := false
	for _, sample := range samples {
		gap := now.Sub(sample.at) // 由旧到新遍历，命中即最早基线
		if gap < minNetRateWindow || gap > maxNetRateWindow {
			continue
		}
		base, ok = sample, true
	}
	if !ok {
		return 0, 0
	}
	return netRates(base, received, sent, now)
}

// netRates 用两次采样的累计计数差算实时速率；
// 计数器回绕或换容器时返回 0，避免出现负值或离谱峰值。
func netRates(prev netCounterSample, received, sent uint64, at time.Time) (float64, float64) {
	if prev.at.IsZero() || !at.After(prev.at) {
		return 0, 0
	}
	elapsed := at.Sub(prev.at)
	if elapsed > maxNetRateWindow {
		return 0, 0
	}
	seconds := elapsed.Seconds()
	if seconds <= 0 || received < prev.received || sent < prev.sent {
		return 0, 0
	}
	return round2(float64(received-prev.received) / seconds), round2(float64(sent-prev.sent) / seconds)
}

// appendNetSample 追加一份快照，并把容量封顶在 netRateSnapshots。
func appendNetSample(samples []netCounterSample, sample netCounterSample) []netCounterSample {
	samples = append(samples, sample)
	if len(samples) > netRateSnapshots {
		samples = append([]netCounterSample(nil), samples[len(samples)-netRateSnapshots:]...)
	}
	return samples
}

// netCounters 读取 /proc/net/dev 中每块非回环网卡的累计收发字节。
func netCounters() []netCounter {
	return parseNetCounters(readLines(`/proc/net/dev`))
}

// parseNetCounters 解析 /proc/net/dev 内容。字段顺序：
// 接收字节、包数、错误、丢弃、FIFO、帧、压缩、多播；发送字节在索引 8。
func parseNetCounters(lines []string) []netCounter {
	list := make([]netCounter, 0, len(lines))
	for _, line := range lines {
		name, rest, ok := cut(line, `:`)
		if !ok {
			continue
		}
		name = trimLabel(name)
		if strings.Compare(name, `lo`) == 0 || strings.Compare(name, ``) == 0 {
			continue
		}
		fields := splitFields(rest)
		if len(fields) < 9 {
			continue
		}
		list = append(list, netCounter{
			name:     name,
			received: parseUint(fields[0]), // 接收字节
			sent:     parseUint(fields[8]), // 发送字节
		})
	}
	return list
}

// processCount 统计主机进程数（/proc 下纯数字目录个数）
func processCount() int {
	entries, err := osReadDir(`/proc`)
	if err != nil {
		return 0
	}
	count := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if isNumeric(entry.Name()) {
			count++
		}
	}
	return count
}

// isNumeric 判断字符串是否全为数字（进程目录名形态）
func isNumeric(s string) bool {
	if strings.Compare(s, ``) == 0 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
