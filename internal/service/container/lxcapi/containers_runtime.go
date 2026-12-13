package lxcapi

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/moby/moby/api/types/container"
)

// handleLogs 读取 LXC 日志。LXC 默认写到 /var/log/lxc/<name>.log（部分
// 发行版是 lxc-<name>.log）；找不到文件时返回空流，不当作失败。
func handleLogs(w http.ResponseWriter, r *http.Request, name string) {
	cfg := readContainerConfig(name)
	paths := []string{}
	if v := cfg.values[`lxc.log.file`]; strings.Compare(v, ``) != 0 {
		paths = append(paths, v)
	}
	paths = append(paths,
		filepath.Join(`/var/log/lxc`, name+`.log`),
		filepath.Join(`/var/log/lxc`, `lxc-`+name+`.log`),
	)
	var file *os.File
	for _, path := range paths {
		// #nosec G304 G703 -- 日志路径来自固定 /var/log/lxc 列表，文件名由容器名校验后拼接。
		f, err := os.Open(path)
		if err == nil {
			file = f
			break
		}
	}
	if file == nil {
		w.Header().Set(`Content-Type`, `application/octet-stream`)
		w.WriteHeader(http.StatusOK)
		return
	}
	defer func() { _ = file.Close() }()

	tail, _ := strconv.Atoi(r.URL.Query().Get(`tail`))
	if tail > 0 {
		frameLogTail(file, tail, w)
		return
	}
	if strings.Compare(r.URL.Query().Get(`follow`), `1`) == 0 || strings.Compare(r.URL.Query().Get(`follow`), `true`) == 0 {
		followLog(w, r.Context(), file)
		return
	}
	bw := newFrameWriter(w)
	sc := bufio.NewScanner(file)
	for sc.Scan() {
		if _, err := bw.Write([]byte(sc.Text() + "\n")); err != nil {
			return
		}
	}
}

func frameLogTail(file *os.File, tail int, w http.ResponseWriter) {
	lines := []string{}
	sc := bufio.NewScanner(file)
	for sc.Scan() {
		lines = append(lines, sc.Text())
		if len(lines) > tail {
			lines = lines[1:]
		}
	}
	bw := newFrameWriter(w)
	for _, line := range lines {
		_, _ = bw.Write([]byte(line + "\n"))
	}
}

func followLog(w http.ResponseWriter, ctx context.Context, file *os.File) {
	flusher, _ := w.(http.Flusher)
	bw := newFrameWriter(w)
	reader := bufio.NewReader(file)
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		line, err := reader.ReadString('\n')
		if len(line) > 0 {
			_, _ = bw.Write([]byte(line))
			if flusher != nil {
				flusher.Flush()
			}
		}
		if err == io.EOF {
			time.Sleep(200 * time.Millisecond)
			continue
		}
		if err != nil {
			return
		}
	}
}

func handleStats(w http.ResponseWriter, name string) {
	if handleCgroupStats(w, name) {
		return
	}
	handleLegacyStats(w, name)
}

// handleCgroupStats 读取 cgroup2 累计 CPU、内存与进程数，并带上上一轮采样，
// 让上层按 Docker stats 的差值公式计算真实 CPU 使用率。
func handleCgroupStats(w http.ResponseWriter, name string) bool {
	snap, ok := readContainerCgroupSnapshot(name)
	if !ok {
		return false
	}
	prev, elapsed := takeCPUSample(name, snap.CPUTotalUsec)
	now := time.Now()
	cores := uint32(snap.HostCPUs) // #nosec G115 -- NumCPU 远小于 uint32 上限
	if cores == 0 {
		cores = 1
	}
	cpuStats := container.CPUStats{
		CPUUsage:    container.CPUUsage{TotalUsage: snap.CPUTotalUsec * 1000},
		OnlineCPUs:  cores,
		SystemUsage: 1,
	}
	preStats := container.CPUStats{
		CPUUsage:    container.CPUUsage{TotalUsage: snap.CPUTotalUsec * 1000},
		OnlineCPUs:  cores,
		SystemUsage: 1,
	}
	preRead := time.Time{}
	if !prev.at.IsZero() && elapsed > 0 && snap.CPUTotalUsec >= prev.usec {
		cpuStats.SystemUsage = uint64(elapsed.Nanoseconds()) * uint64(cores) // #nosec G115 -- elapsed 为正且远小于 uint64 上限
		preStats.CPUUsage.TotalUsage = prev.usec * 1000
		preStats.SystemUsage = 0
		preRead = prev.at
	}
	memLimit := snap.MemoryMax
	if memLimit == 0 {
		memLimit = snap.HostMemory
	}
	memStats := map[string]uint64{}
	if snap.MemoryCache > 0 {
		memStats[`inactive_file`] = snap.MemoryCache
	}
	writeJSON(w, http.StatusOK, container.StatsResponse{
		ID: name, Name: name, Read: now, PreRead: preRead, OSType: `linux`,
		CPUStats: cpuStats, PreCPUStats: preStats,
		MemoryStats: container.MemoryStats{
			Usage: snap.MemoryCurrent, Limit: memLimit, Stats: memStats,
		},
		NumProcs: uint32(snap.PidsCurrent), // #nosec G115 -- 进程数远小于 uint32 上限
	})
	return true
}

// handleLegacyStats 兼容没有 cgroup2 payload 的宿主，沿用 lxc-info 输出。
func handleLegacyStats(w http.ResponseWriter, name string) {
	out, _ := runLXCTimeout(`info`, 10*time.Second, `-n`, name, `-S`, `-H`)
	memUsage, memLimit := int64(0), int64(0)
	cpuSeconds := 0.0
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.Compare(line, ``) == 0 {
			continue
		}
		lower := strings.ToLower(line)
		switch {
		case strings.HasPrefix(lower, `memory use:`):
			memUsage = parseLXCSize(strings.TrimSpace(line[len(`memory use:`):]))
		case strings.HasPrefix(lower, `memory limit:`):
			memLimit = parseLXCSize(strings.TrimSpace(line[len(`memory limit:`):]))
		case strings.HasPrefix(lower, `cpu use:`):
			cpuSeconds = parseLXCDuration(strings.TrimSpace(line[len(`cpu use:`):]))
		}
	}
	if memLimit == 0 {
		memLimit = readContainerConfig(name).memoryLimit()
	}
	writeJSON(w, http.StatusOK, container.StatsResponse{
		ID: name, Name: name, Read: time.Now(), OSType: `linux`,
		MemoryStats: container.MemoryStats{Usage: uint64(memUsage), Limit: uint64(memLimit)},
		CPUStats: container.CPUStats{
			CPUUsage:    container.CPUUsage{TotalUsage: uint64(cpuSeconds * 1e9)},
			SystemUsage: 1,
		},
	})
}
