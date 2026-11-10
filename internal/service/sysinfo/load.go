package sysinfo

// collectLoad 采集系统负载（1/5/15 分钟），负载值为空时返回全 0
func collectLoad(m *Metrics) {
	fields := fieldsOfFirstLine(`/proc/loadavg`)
	if len(fields) < 3 {
		return
	}
	m.Load1 = parseFloat(fields[0])
	m.Load5 = parseFloat(fields[1])
	m.Load15 = parseFloat(fields[2])
	cpuFields := fieldsOfFirstLine(`/proc/cpuinfo`)
	var cores float64
	if len(cpuFields) > 0 {
		cores = parseFloat(cpuFields[0])
	}
	if cores <= 0 {
		cores = float64(cpuCoreCount())
	}
	if cores <= 0 {
		return
	}
	// 负载为「可运行 + 不可中断」进程数，按核心数折算为百分比便于直观对比
	m.Load1Pct = round2(m.Load1 / cores * 100)
	m.Load5Pct = round2(m.Load5 / cores * 100)
	m.Load15Pct = round2(m.Load15 / cores * 100)
}

// fieldsOfFirstLine 返回文件首行按空白切分的结果（跳过空行）
func fieldsOfFirstLine(path string) []string {
	lines := readLines(path)
	if len(lines) == 0 {
		return nil
	}
	return splitFields(lines[0])
}
