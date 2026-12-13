// cgroup_stats.go LXC cgroup 资源快照与 CPU 采样缓存。
//
// LXC 5 在 cgroup2 宿主机上把容器放在 /sys/fs/cgroup/lxc.payload.<name>；
// lxc-info -S 在部分发行版只输出网卡计数，读 cgroup 文件更可靠，也避免每次
// 采样都 fork lxc-info。CPU 使用率需要两次累计计数做差分，缓存放进程内。
package lxcapi

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const cgroup2Root = `/sys/fs/cgroup`

// cgroupSnapshot 一次容器 cgroup 读取结果。0 值表示未知或 max（不限）。
type cgroupSnapshot struct {
	CPUTotalUsec  uint64
	MemoryCurrent uint64
	MemoryMax     uint64
	SwapCurrent   uint64
	SwapMax       uint64
	PidsCurrent   uint64
	MemoryCache   uint64
	CPUSet        string
	CPUCores      int
	HostCPUs      int
	HostMemory    uint64
}

type cgroupCPUSample struct {
	usec uint64
	at   time.Time
}

var cgroupCPUSamples sync.Map

// cgroupVersion 当前宿主机 cgroup 版本；存在 cgroup.controllers 视为 v2。
func cgroupVersion() int {
	if _, err := os.Stat(filepath.Join(cgroup2Root, `cgroup.controllers`)); err == nil {
		return 2
	}
	return 1
}

// cgroupV2PayloadPath 返回 cgroup2 下 LXC payload 目录。
func cgroupV2PayloadPath(name string) (string, bool) {
	if cgroupVersion() != 2 || !validContainerName(name) {
		return ``, false
	}
	path := filepath.Join(cgroup2Root, `lxc.payload.`+name)
	if _, err := os.Stat(path); err != nil { // #nosec G703 -- name 已通过 validContainerName 校验
		return ``, false
	}
	return path, true
}

// readContainerCgroupSnapshot 读取运行中容器的 cgroup2 资源快照。
func readContainerCgroupSnapshot(name string) (cgroupSnapshot, bool) {
	path, ok := cgroupV2PayloadPath(name)
	if !ok {
		return cgroupSnapshot{}, false
	}
	snap := cgroupSnapshot{
		CPUTotalUsec:  readCgroupUint(filepath.Join(path, `cpu.stat`), `usage_usec`),
		MemoryCurrent: readCgroupUint(filepath.Join(path, `memory.current`), ``),
		MemoryMax:     readCgroupUint(filepath.Join(path, `memory.max`), ``),
		SwapCurrent:   readCgroupUint(filepath.Join(path, `memory.swap.current`), ``),
		SwapMax:       readCgroupUint(filepath.Join(path, `memory.swap.max`), ``),
		PidsCurrent:   readCgroupUint(filepath.Join(path, `pids.current`), ``),
		MemoryCache:   readCgroupUint(filepath.Join(path, `memory.stat`), `inactive_file`),
		CPUSet:        strings.TrimSpace(readCgroupText(filepath.Join(path, `cpuset.cpus`))),
		HostCPUs:      runtime.NumCPU(),
		HostMemory:    hostMemoryBytes(),
	}
	snap.CPUCores = countCPUSet(snap.CPUSet)
	return snap, true
}

// readCgroupText 读取 cgroup 文件原文（用于 cpuset 表达式）。
func readCgroupText(path string) string {
	// #nosec G304 -- 路径由固定 cgroup2 根与已校验容器名拼接。
	b, err := os.ReadFile(path)
	if err != nil {
		return ``
	}
	return string(b)
}

// readCgroupUint 读取 cgroup 文件中的数值；key 为空时读整个文件。
// "max" 与不存在的文件都返回 0，由调用方解释为“不限 / 未知”。
func readCgroupUint(path, key string) uint64 {
	// #nosec G304 -- 路径由固定 cgroup2 根与已校验容器名拼接。
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	if strings.Compare(key, ``) == 0 {
		value := strings.TrimSpace(string(b))
		if strings.Compare(value, `max`) == 0 {
			return 0
		}
		n, _ := strconv.ParseUint(value, 10, 64)
		return n
	}
	for _, line := range strings.Split(string(b), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || strings.Compare(fields[0], key) != 0 {
			continue
		}
		n, _ := strconv.ParseUint(fields[1], 10, 64)
		return n
	}
	return 0
}

// hostMemoryBytes 读取宿主机总内存（/proc/meminfo MemTotal）。
func hostMemoryBytes() uint64 {
	// #nosec G304 -- 固定的 /proc/meminfo。
	b, err := os.ReadFile(`/proc/meminfo`)
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || strings.Compare(strings.TrimSuffix(fields[0], `:`), `MemTotal`) != 0 {
			continue
		}
		n, _ := strconv.ParseUint(fields[1], 10, 64)
		return n * 1024
	}
	return 0
}

// takeCPUSample 记录本轮累计 CPU 时间并返回上一轮样本与间隔。
// 第一次采样只建立基线；容器停止后计数消失，下一轮会重新建立。
func takeCPUSample(name string, usec uint64) (cgroupCPUSample, time.Duration) {
	now := time.Now()
	var prev cgroupCPUSample
	if prevValue, ok := cgroupCPUSamples.Load(name); ok {
		prev, _ = prevValue.(cgroupCPUSample)
	}
	cgroupCPUSamples.Store(name, cgroupCPUSample{usec: usec, at: now})
	if prev.at.IsZero() {
		return cgroupCPUSample{}, 0
	}
	return prev, now.Sub(prev.at)
}

// cpuPercentFromSample 用上一轮累计 CPU 时间差计算使用率（100% = 一个逻辑核）。
func cpuPercentFromSample(name string, usec uint64) float64 {
	prev, elapsed := takeCPUSample(name, usec)
	if elapsed <= 0 || usec < prev.usec {
		return 0
	}
	pct := float64(usec-prev.usec) / 1e6 / elapsed.Seconds() * 100
	return float64(int(pct*100+0.5)) / 100
}

// forgetCgroupSample 容器停止或删除后清理采样，避免名称复用拿到旧基线。
func forgetCgroupSample(name string) {
	cgroupCPUSamples.Delete(name)
}
