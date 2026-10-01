package sysinfo

// collectMemory 采集内存与交换分区使用情况（/proc/meminfo）
func collectMemory(m *Metrics) {
	info := memInfo()
	if len(info) == 0 {
		m.Warnings = append(m.Warnings, `无法读取 /proc/meminfo，内存使用率不可用`)
		return
	}
	// 与 free 命令一致：available 优先，缺失时按 free + buffers + cached 估算
	total := info[`MemTotal`]
	avail, ok := info[`MemAvailable`]
	if !ok {
		avail = info[`MemFree`] + info[`Buffers`] + info[`Cached`] + info[`SReclaimable`]
	}
	m.Memory = newUsage(total, avail)

	swapTotal := info[`SwapTotal`]
	if swapTotal == 0 {
		m.Swap = Usage{Available: false}
		return
	}
	m.Swap = newUsage(swapTotal, info[`SwapFree`])
}

// newUsage 由「总量 + 可用量」构建容量型指标
func newUsage(total, free uint64) Usage {
	if total == 0 {
		return Usage{Available: false}
	}
	if free > total {
		free = total
	}
	used := total - free
	return Usage{
		Total:     total,
		Used:      used,
		Free:      free,
		Percent:   percent(used, total),
		Available: true,
	}
}

// memInfo 解析 /proc/meminfo，返回以字节为单位的各项指标
func memInfo() map[string]uint64 {
	lines := readLines(`/proc/meminfo`)
	if len(lines) == 0 {
		return nil
	}
	result := make(map[string]uint64, len(lines))
	for _, line := range lines {
		key, value, ok := stringsCutKV(line)
		if !ok {
			continue
		}
		result[key] = value
	}
	return result
}

// stringsCutKV 解析「Key: value kB」形式的一行，并把 kB 换算为字节
func stringsCutKV(line string) (string, uint64, bool) {
	key, rest, ok := cut(line, `:`)
	if !ok {
		return ``, 0, false
	}
	fields := splitFields(rest)
	if len(fields) == 0 {
		return ``, 0, false
	}
	value := parseUint(fields[0])
	if len(fields) > 1 && equalFold(fields[1], `kB`) {
		value *= 1024
	}
	return key, value, true
}
