package sysinfo

import (
	"strings"
	"time"
)

// collectEnvironment 采集环境信息（内部实现，便于将来替换数据源）
func (s *Service) collectEnvironment() *Environment {
	info := &Environment{
		Kernel:     trimLabel(readText(`/proc/sys/kernel/osrelease`)),
		Arch:       archName(),
		CPUModel:   cpuModel(),
		CPUCores:   cpuCoreCount(),
		GoVersion:  goVersion(),
		StartTime:  processStart.Unix(),
		ProcUptime: int64(time.Since(processStart).Seconds()),
	}
	if strings.Compare(info.Kernel, ``) == 0 {
		info.Kernel = output(`uname`, `-r`)
	}
	info.OS, info.OSFamily = osRelease()
	if strings.Compare(info.OS, ``) == 0 {
		info.OS = info.Kernel
	}
	info.Hostname = hostname()
	if boot := bootTime(); boot > 0 {
		info.BootTime = boot
		info.Uptime = int64(time.Since(time.Unix(boot, 0)).Seconds())
	}
	info.LocalIPs, info.DefaultIP, info.DefaultNIC = network()
	if info.LocalIPs == nil {
		info.LocalIPs = []IP{}
	}
	return info
}

// hostname 当前主机名（失败返回 unknown）
func hostname() string {
	name, err := osHostname()
	if err != nil || strings.Compare(name, ``) == 0 {
		return `unknown`
	}
	return name
}
