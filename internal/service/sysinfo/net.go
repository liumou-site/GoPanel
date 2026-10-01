package sysinfo

// collectNetwork 采集网络累计流量与进程数（取仪表盘展示所需的汇总值）
func collectNetwork(m *Metrics) {
	received, sent := netTotal()
	m.NetReceived = received
	m.NetSent = sent
	m.Processes = processCount()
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
