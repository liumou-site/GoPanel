// panel_runtime.go 主程序（面板进程自身）的运行信息与性能数据。
//
// 与宿主机指标（Metrics，整机口径）互补：这里只看面板进程自己——
// CPU 占用、内存（RSS / Go 堆）、goroutine / 线程数、GC 统计、版本与
// 运行时长。「面板越跑越慢 / 内存涨了」这类问题第一现场就是这组数。
//
// CPU 占用为采样值：相邻两次请求之间 utime+stime 的增量除以墙钟增量
// （多核可超 100%）；进程启动后首次请求返回自启动以来的平均值。
// 非 Linux（无 /proc）时 CPU / RSS 置 0，其余字段仍有效。
package sysinfo

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/bootstrap"
)

// PanelRuntime 主程序运行信息（GET /system/panel 响应 data）。
type PanelRuntime struct {
	Version    string  `json:"version"`     // 版本号
	Commit     string  `json:"commit"`      // 提交哈希（未知为 unknown）
	BuildTime  string  `json:"build_time"`  // 构建时间（RFC3339）
	Package    string  `json:"package"`     // 发行包标识 free / pro
	GoVersion  string  `json:"go_version"`  // Go 运行时版本
	OS         string  `json:"os"`          // 运行平台（linux / darwin ...）
	Arch       string  `json:"arch"`        // 架构
	PID        int     `json:"pid"`         // 进程 ID
	StartTime  int64   `json:"start_time"`  // 启动时间（Unix 秒）
	UptimeSec  int64   `json:"uptime_sec"`  // 运行时长（秒）
	CPUPercent float64 `json:"cpu_percent"` // 进程 CPU 占用（%，多核可超 100）
	Goroutines int     `json:"goroutines"`  // goroutine 数
	Threads    int     `json:"threads"`     // 系统线程数
	RSSMB      float64 `json:"rss_mb"`      // 常驻内存（MB）
	HeapAlloc  float64 `json:"heap_alloc"`  // Go 堆已分配（MB）
	HeapSys    float64 `json:"heap_sys"`    // 向系统申请的堆内存（MB）
	GCCount    uint32  `json:"gc_count"`    // GC 总次数
	GCPauseMs  float64 `json:"gc_pause_ms"` // GC 累计暂停（毫秒）
}

// cpuSample CPU 采样状态（相邻请求间隔的增量口径）。
type cpuSample struct {
	mu     sync.Mutex
	ticks  float64 // 上次采样的 utime+stime（时钟 tick）
	wall   float64 // 上次采样的墙钟（秒，单调口径用 time.Since 启动即可）
	hasVal bool
}

// panelCPU 进程级 CPU 采样器（包级单例：全进程一份增量状态）。
var panelCPU cpuSample

// clockTicksPerSecond Linux USER_HZ（主流发行版恒为 100，/proc/self/stat
// 的时间单位；拿不到时按 100 估算——只影响展示精度，不影响量级）。
const clockTicksPerSecond = 100

// PanelRuntime 采集主程序运行信息。
func (s *Service) PanelRuntime() *PanelRuntime {
	info := &PanelRuntime{
		Version:    bootstrap.Version(),
		Commit:     bootstrap.Commit(),
		BuildTime:  bootstrap.BuildTime(),
		Package:    bootstrap.Package(),
		GoVersion:  runtime.Version(),
		OS:         runtime.GOOS,
		Arch:       runtime.GOARCH,
		PID:        os.Getpid(),
		StartTime:  processStart.Unix(),
		UptimeSec:  int64(time.Since(processStart).Seconds()),
		Goroutines: runtime.NumGoroutine(),
	}
	info.Threads, _ = runtime.ThreadCreateProfile(nil)

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	const mb = 1 << 20
	info.HeapAlloc = float64(mem.HeapAlloc) / mb
	info.HeapSys = float64(mem.HeapSys) / mb
	info.GCCount = mem.NumGC
	info.GCPauseMs = float64(mem.PauseTotalNs) / 1e6
	info.RSSMB = processRSSMB()
	info.CPUPercent = panelCPU.percent()
	return info
}

// percent 计算进程 CPU 占用（%）：有上次采样按增量，否则按自启动平均。
func (c *cpuSample) percent() float64 {
	ticks, ok := procCPUSeconds()
	if !ok {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	nowWall := time.Since(processStart).Seconds()
	if !c.hasVal || nowWall <= c.wall || ticks < c.ticks {
		// 首次采样 / 时钟回退（理论上不发生）：记录并按自启动平均
		c.ticks, c.wall, c.hasVal = ticks, nowWall, true
		return avgPercent(ticks, nowWall)
	}
	cpuDelta := (ticks - c.ticks) * clockTicksPerSecond
	wallDelta := nowWall - c.wall
	c.ticks, c.wall = ticks, nowWall
	if wallDelta <= 0 {
		return 0
	}
	return cpuDelta / wallDelta * 100
}

// avgPercent 自启动以来的平均占用（秒 → 百分比）。
func avgPercent(cpuSeconds, wallSeconds float64) float64 {
	if wallSeconds <= 0 {
		return 0
	}
	return cpuSeconds / wallSeconds * 100
}

// procCPUSeconds 读 /proc/self/stat 的 utime+stime（换算为秒）。
func procCPUSeconds() (float64, bool) {
	data, err := os.ReadFile(`/proc/self/stat`) //nolint:gosec // 固定路径
	if err != nil {
		return 0, false
	}
	// 字段按空格切分，但 comm（第 2 字段）可能含空格——以最后一个 ')' 为界跳过
	idx := strings.LastIndexByte(string(data), ')')
	if idx < 0 || idx+2 > len(data) {
		return 0, false
	}
	fields := strings.Fields(string(data[idx+2:]))
	// 跳过 comm 后字段从 3 起：utime=14、stime=15 → 偏移 11、12
	if len(fields) < 13 {
		return 0, false
	}
	utime, err1 := strconv.ParseFloat(fields[11], 64)
	stime, err2 := strconv.ParseFloat(fields[12], 64)
	if err1 != nil || err2 != nil {
		return 0, false
	}
	return utime/clockTicksPerSecond + stime/clockTicksPerSecond, true
}

// processRSSMB 读 /proc/self/status 的 VmRSS（MB）；非 Linux 返回 0。
func processRSSMB() float64 {
	data, err := os.ReadFile(`/proc/self/status`) //nolint:gosec // 固定路径
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, `VmRSS:`) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return 0
		}
		kb, err := strconv.ParseFloat(fields[1], 64)
		if err != nil {
			return 0
		}
		return kb / 1024
	}
	return 0
}
