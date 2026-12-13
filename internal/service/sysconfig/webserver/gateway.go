// gateway.go 网站详情页的 Web 网关服务详情与进程性能采集。
//
// 版本、运行方式、配置目录直接来自 Target；性能数据按主进程读取
// /proc/<pid> 进程树，避免为了几个数字引入 nginx stub_status / caddy
// metrics 的额外配置要求。远程容器无法读取本机 /proc，会返回不可用。
package webserver

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	proxyserverdata "cnb.cool/liumou178/GoPanel/internal/model/proxyserver"
	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
	"cnb.cool/liumou178/GoPanel/internal/service/servicemgr"
)

const clockTicks = 100 // Linux 常见 CLK_TCK；用于把 /proc stat 的 tick 换算为秒。

// FirstAvailableTargetKey 返回首个运行中且可写的已安装目标；没有运行中时
// 回退首个已安装目标，供未记录 deploy_target 的老站点展示网关信息。
func FirstAvailableTargetKey() string {
	firstInstalled := ``
	for _, t := range Targets() {
		if !t.Installed {
			continue
		}
		if t.Running && t.Writable {
			return t.Key
		}
		if strings.Compare(firstInstalled, ``) == 0 {
			firstInstalled = t.Key
		}
	}
	return firstInstalled
}

// GatewayDetail 按目标键与站点监听端口采集网关服务详情。
func GatewayDetail(key string, listenPort int) proxyserverdata.GatewayDetail {
	key = strings.TrimSpace(key)
	if strings.Compare(key, ``) == 0 {
		key = FirstAvailableTargetKey()
	}
	target := ResolveTarget(key)
	d := proxyserverdata.GatewayDetail{
		Key: key, CollectedAt: time.Now().Unix(),
	}
	if target == nil {
		d.MetricsError = `未找到已安装的 Web 网关服务`
		return d
	}
	d.Key = target.Key
	d.Kind = target.Kind
	d.DisplayName = target.DisplayName
	d.RunMode = string(target.RunMode)
	d.Unit = target.Unit
	d.Container = target.Container
	d.ContainerID = target.ContainerID
	d.NetworkMode = target.NetworkMode
	d.ConfDir = target.ConfDir
	d.Version = target.Version
	d.Installed = target.Installed
	d.Running = target.Running
	d.Writable = target.Writable
	d.Warning = target.Warning
	if !target.Installed || !target.Running {
		d.MetricsError = `服务未运行，无法采集进程性能数据`
		return d
	}
	pid, err := targetMainPID(target)
	if err != nil || pid <= 0 {
		d.MetricsError = `未找到服务主进程`
		if err != nil {
			d.MetricsError = err.Error()
		}
		return d
	}
	tree, err := collectProcessTree(pid)
	if err != nil {
		d.MetricsError = err.Error()
		return d
	}
	d.PID = pid
	d.MetricsAvailable = true
	d.CPUPercent = tree.cpuPercent
	d.MemoryRSSBytes = tree.rssBytes
	d.ProcessCount = tree.count
	d.WorkerCount = tree.workers
	d.ThreadCount = tree.threads
	d.UptimeSeconds = tree.uptimeSeconds
	if listenPort > 0 {
		d.Connections = countEstablishedConnections(pid, listenPort)
	}
	return d
}

// targetMainPID 获取服务主进程 PID。
func targetMainPID(target *Target) (int, error) {
	if target.RunMode.IsContainer() {
		if strings.Compare(target.ContainerID, ``) == 0 {
			return 0, fmt.Errorf(`未找到容器实例`)
		}
		// 远程引擎的 PID 不在本机，读 /proc 会失败；先探测是否可见。
		return servicemgr.Svc.ContainerPID(target.ContainerID)
	}
	unit := strings.TrimSpace(target.Unit)
	if strings.Compare(unit, ``) == 0 {
		return 0, fmt.Errorf(`未探测到 systemd unit`)
	}
	out, err := exec.Command(`systemctl`, `show`, unit, `--property=MainPID`, `--value`).Output() // #nosec G204 -- unit 由面板探测的已安装 Web 服务产生，不接受用户输入。
	if err != nil {
		return 0, fmt.Errorf(`读取 %s 主进程失败: %w`, unit, err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil || pid <= 0 {
		return 0, fmt.Errorf(`%s 未返回有效主进程`, unit)
	}
	return pid, nil
}

type processTreeStats struct {
	cpuPercent    float64
	rssBytes      int64
	count         int
	workers       int
	threads       int
	uptimeSeconds int64
}

type procStat struct {
	pid, ppid, threads int
	rssBytes           int64
	cpuTicks, start    uint64
}

// collectProcessTree 汇总主进程及其全部子孙进程的 CPU/RSS/线程数。
func collectProcessTree(root int) (processTreeStats, error) {
	entries, err := os.ReadDir(`/proc`)
	if err != nil {
		return processTreeStats{}, fmt.Errorf(`读取 /proc 失败: %w`, err)
	}
	stats := make(map[int]procStat, len(entries))
	children := make(map[int][]int, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		st, err := readProcStat(pid)
		if err != nil {
			continue
		}
		stats[pid] = st
		children[st.ppid] = append(children[st.ppid], pid)
	}
	if _, ok := stats[root]; !ok {
		return processTreeStats{}, fmt.Errorf(`进程 %d 不存在`, root)
	}
	var out processTreeStats
	queue := []int{root}
	seen := map[int]bool{}
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		if seen[pid] {
			continue
		}
		seen[pid] = true
		st, ok := stats[pid]
		if !ok {
			continue
		}
		out.count++
		out.rssBytes += st.rssBytes
		out.threads += st.threads
		queue = append(queue, children[pid]...)
	}
	rootStat := stats[root]
	out.workers = out.count - 1
	if out.workers < 0 {
		out.workers = 0
	}
	// uptime 取系统启动至今秒数，start 为进程启动时的系统 tick；差值即进程运行时长。
	var uptime, load float64
	if data, err := os.ReadFile(`/proc/uptime`); err == nil {
		_, _ = fmt.Sscanf(string(data), `%f %f`, &uptime, &load)
	}
	elapsed := uptime - float64(rootStat.start)/clockTicks
	if elapsed > 0 {
		out.uptimeSeconds = int64(elapsed)
		var ticks uint64
		for pid := range seen {
			ticks += stats[pid].cpuTicks
		}
		out.cpuPercent = float64(ticks) / clockTicks / elapsed * 100
	}
	return out, nil
}

func readProcStat(pid int) (procStat, error) {
	path := filepath.Join(`/proc`, strconv.Itoa(pid), `stat`)
	data, err := os.ReadFile(path) // #nosec G304 -- /proc 下数字 PID 固定路径。
	if err != nil {
		return procStat{}, err
	}
	text := string(data)
	idx := strings.LastIndex(text, `)`)
	if idx < 0 || idx+2 >= len(text) {
		return procStat{}, fmt.Errorf(`解析进程 %d 状态失败`, pid)
	}
	fields := strings.Fields(text[idx+2:])
	if len(fields) < 22 {
		return procStat{}, fmt.Errorf(`进程 %d 状态字段不足`, pid)
	}
	ppid, _ := strconv.Atoi(fields[1])
	utime, _ := strconv.ParseUint(fields[11], 10, 64)
	stime, _ := strconv.ParseUint(fields[12], 10, 64)
	threads, _ := strconv.Atoi(fields[17])
	start, _ := strconv.ParseUint(fields[19], 10, 64)
	rssPages, _ := strconv.ParseInt(fields[21], 10, 64)
	return procStat{
		pid: pid, ppid: ppid, threads: threads,
		rssBytes: rssPages * int64(os.Getpagesize()),
		cpuTicks: utime + stime, start: start,
	}, nil
}

// countEstablishedConnections 统计进程网络命名空间内监听端口的 ESTABLISHED 连接。
func countEstablishedConnections(pid, port int) int {
	count := 0
	for _, name := range []string{`tcp`, `tcp6`} {
		path := filepath.Join(`/proc`, strconv.Itoa(pid), `net`, name)
		data, err := os.ReadFile(path) // #nosec G304 -- /proc 下数字 PID 固定路径。
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n")[1:] {
			fields := strings.Fields(line)
			if len(fields) < 4 || fields[3] != `01` { // 01 = ESTABLISHED
				continue
			}
			local := fields[1]
			pos := strings.LastIndex(local, `:`)
			if pos < 0 {
				continue
			}
			value, err := strconv.ParseInt(local[pos+1:], 16, 32)
			if err == nil && int(value) == port {
				count++
			}
		}
	}
	return count
}

// RunModeText 将运行方式渲染为前端可直接展示的文案。
func RunModeText(mode servicemgrdata.RunMode) string {
	if mode.IsContainer() {
		return `容器`
	}
	return `宿主原生`
}
