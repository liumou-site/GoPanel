package sysinfo

import "time"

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
)

// netCounterSample 累计收发计数的时刻快照（速率差值的基线）
type netCounterSample struct {
	at       time.Time // 采集时刻
	received uint64    // 累计接收字节（不含回环）
	sent     uint64    // 累计发送字节（不含回环）
}

// collectNetwork 采集网络累计流量、实时网速与进程数（取仪表盘展示所需的汇总值）
func (s *Service) collectNetwork(m *Metrics) {
	received, sent := netTotal()
	m.NetReceived = received
	m.NetSent = sent
	m.Processes = processCount()
	s.applyNetRate(m, received, sent)
	// 归档本次累计计数：本轮速率的基线留给后续采集复用
	s.netMu.Lock()
	s.netSamples = append(s.netSamples, netCounterSample{
		at:       time.UnixMilli(m.CollectedAt),
		received: received,
		sent:     sent,
	})
	if len(s.netSamples) > netRateSnapshots {
		s.netSamples = append([]netCounterSample(nil), s.netSamples[len(s.netSamples)-netRateSnapshots:]...)
	}
	s.netMu.Unlock()
}

// applyNetRate 以合适间隔的历史快照为基线，算出本次的上传 / 下载速率（字节/秒）。
// 基线读数比本次更大（网卡热插拔 / 计数回退）时按 0 处理，不给出负数噪声。
func (s *Service) applyNetRate(m *Metrics, received, sent uint64) {
	now := time.UnixMilli(m.CollectedAt)
	var base netCounterSample
	ok := false
	s.netMu.Lock()
	for _, sample := range s.netSamples {
		gap := now.Sub(sample.at) // 由旧到新遍历，命中即最早基线
		if gap < minNetRateWindow || gap > maxNetRateWindow {
			continue
		}
		base, ok = sample, true // 取窗口内最早的一份，间隔尽可能长
	}
	s.netMu.Unlock()
	if !ok {
		return
	}
	seconds := now.Sub(base.at).Seconds()
	if seconds <= 0 {
		return
	}
	if received >= base.received {
		m.NetDown = float64(received-base.received) / seconds
	}
	if sent >= base.sent {
		m.NetUp = float64(sent-base.sent) / seconds
	}
}

// netTotal 汇总 /proc/net/dev 中各网卡的累计收发字节（跳过回环）
func netTotal() (received, sent uint64) {
	for _, line := range readLines(`/proc/net/dev`) {
		name, rest, ok := cut(line, `:`)
		if !ok {
			continue
		}
		name = trimLabel(name)
		if name == `lo` || name == `` {
			continue
		}
		fields := splitFields(rest)
		if len(fields) < 9 {
			continue
		}
		received += parseUint(fields[0]) // 接收字节
		sent += parseUint(fields[8])     // 发送字节
	}
	return received, sent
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
	if s == `` {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
