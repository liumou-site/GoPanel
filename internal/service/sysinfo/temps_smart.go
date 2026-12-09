// temps_smart.go 磁盘温度的 smartctl 回退采集：
// hwmon（nvme / drivetemp）未覆盖的 SATA 磁盘经 smartctl -A 读取温度，
// 结果独立缓存 5 分钟并后台刷新，绝不阻塞指标采集锁。
package sysinfo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// smartTemps 返回 smartctl 磁盘温度缓存；过期时触发一次后台刷新（不阻塞）
func (s *Service) smartTemps() map[string]*DiskTemp {
	s.smartMu.Lock()
	defer s.smartMu.Unlock()
	if s.smartCache == nil || time.Since(s.smartAt) >= smartctlCacheTTL {
		if !s.smartRefreshing {
			s.smartRefreshing = true
			go s.refreshSmartTemps()
		}
	}
	out := make(map[string]*DiskTemp, len(s.smartCache))
	for device, temp := range s.smartCache {
		out[device] = temp
	}
	return out
}

// refreshSmartTemps 逐块 SATA 磁盘执行 smartctl 采集温度（后台 goroutine）
func (s *Service) refreshSmartTemps() {
	defer func() {
		s.smartMu.Lock()
		s.smartRefreshing = false
		s.smartAt = time.Now()
		s.smartMu.Unlock()
	}()
	bin, err := exec.LookPath(smartctlPath)
	if err != nil {
		return
	}
	entries, err := os.ReadDir(`/sys/block`)
	if err != nil {
		return
	}
	result := map[string]*DiskTemp{}
	for _, entry := range entries {
		device := entry.Name()
		// 仅探测 SATA 常见的 sdX；nvme 走 hwmon，loop/ram 无温度
		if !strings.HasPrefix(device, `sd`) {
			continue
		}
		celsius, ok := smartctlTemperature(bin, filepath.Join(`/dev`, device))
		if !ok {
			continue
		}
		result[device] = &DiskTemp{Device: device, Celsius: celsius, Source: `smartctl`}
	}
	s.smartMu.Lock()
	s.smartCache = result
	s.smartAt = time.Now()
	s.smartMu.Unlock()
}

// smartctlTemperature 解析 smartctl -A 输出中的温度：
// SATA 取 194 Temperature_Celsius 的 RAW 值，NVMe 取 "Temperature: N Celsius"。
func smartctlTemperature(bin, device string) (float64, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), smartctlTimeout)
	defer cancel()
	// #nosec G204 -- bin 为内置候选路径之一（smartctl/smartctl 的绝对路径），device 为 /dev/* 块设备
	out, err := exec.CommandContext(ctx, bin, `-A`, device).Output()
	if err != nil && len(out) == 0 {
		return 0, false
	}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		// SATA: "194 Temperature_Celsius  0x0022  038  053  000  Old_age  Always  -  38"
		if len(fields) >= 10 && strings.Compare(fields[0], `194`) == 0 {
			raw := fields[9]
			if idx := strings.Index(raw, `(`); idx > 0 {
				raw = raw[:idx]
			}
			if value, convErr := strconv.ParseFloat(strings.TrimSpace(raw), 64); convErr == nil && value > 0 && value < 150 {
				return value, true
			}
		}
		// NVMe: "Temperature: 40 Celsius"
		if strings.Compare(fields[0], `Temperature:`) == 0 && len(fields) >= 3 {
			if value, convErr := strconv.ParseFloat(fields[1], 64); convErr == nil && value > 0 && value < 150 {
				return value, true
			}
		}
	}
	return 0, false
}
