package sysinfo

import (
	"runtime"
	"strings"
	"sync"
	"time"
)

// prevCPU 上一次 CPU 采样（用于计算两次采样的差值使用率）
var (
	cpuMu   sync.Mutex
	prevCPU *cpuStat
	lastAt  time.Time
)

// cpuStat /proc/stat 中 cpu 行的累计时间片
type cpuStat struct {
	Total uint64 // 全部时间片合计
	Idle  uint64 // 空闲（含 iowait）时间片
}

// sampleCPU 读取 /proc/stat 的 cpu 汇总行
func sampleCPU() *cpuStat {
	fields := fieldsOfFirstLine(`/proc/stat`)
	if len(fields) < 5 || strings.Compare(fields[0], `cpu`) != 0 {
		return nil
	}
	stat := &cpuStat{}
	for i, value := range fields[1:] {
		v := parseUint(value)
		stat.Total += v
		if i == 3 || i == 4 { // idle + iowait
			stat.Idle += v
		}
	}
	if stat.Total == 0 {
		return nil
	}
	return stat
}

// collectCPU 计算 CPU 使用率。
// 计算方式：本次与上次采样的时间片差值；首次采集无历史数据时，
// 等待一个短间隔（约 200ms）后重新采样，保证仪表盘首屏即有数据。
func collectCPU(m *Metrics) {
	cpuMu.Lock()
	defer cpuMu.Unlock()
	cur := sampleCPU()
	prev := prevCPU
	if cur == nil {
		m.Warnings = append(m.Warnings, `无法读取 /proc/stat，CPU 使用率不可用`)
		return
	}
	if prev == nil || cur.Total < prev.Total {
		// 首次采集（或计数器回绕）：短暂等待后重新采样
		time.Sleep(cpuSampleInterval)
		prev = cur
		cur = sampleCPU()
		if cur == nil {
			m.Warnings = append(m.Warnings, `无法读取 /proc/stat，CPU 使用率不可用`)
			return
		}
	}
	prevCPU, lastAt = cur, time.Now()
	_ = lastAt
	totalDiff := cur.Total - prev.Total
	idleDiff := cur.Idle - prev.Idle
	if totalDiff == 0 {
		return
	}
	used := float64(totalDiff-idleDiff) / float64(totalDiff) * 100
	m.CPU = Percent{Percent: round2(used), Available: true}
}

// cpuCoreCount 逻辑核心数（/proc/stat 缺失时回退到运行时信息）
func cpuCoreCount() int {
	return runtime.NumCPU()
}

// cpuSampleInterval 首次采集 CPU 使用率时的采样间隔
const cpuSampleInterval = 200 * time.Millisecond

// ensureStrings 为 nil 切片提供空实现，避免 JSON 输出 null
func ensureStrings(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

// trimLabel 清理从系统文件中读取的展示文本（合并空白、去引号）
func trimLabel(v string) string {
	return strings.Trim(strings.Join(strings.Fields(v), ` `), `"`)
}
