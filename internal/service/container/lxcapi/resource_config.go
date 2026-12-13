// resource_config.go LXC 容器 CPU / 内存规格的配置读写。
//
// 规格只认 cgroup2 键：create 流程与当前宿主机均使用 lxc.cgroup2.*。
// 改写时只删除受管的 CPU / 内存键，保留 include、网络与其他自定义配置。
package lxcapi

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	mobycontainer "github.com/moby/moby/api/types/container"
)

// resourceSpec 从 config 解析出的资源规格；0 表示不限。
type resourceSpec struct {
	CPUCores    int
	MemoryBytes int64
	SwapBytes   int64
}

var resourceConfigKeys = map[string]bool{
	`lxc.cgroup2.cpuset.cpus`:                true,
	`lxc.cgroup2.memory.max`:                 true,
	`lxc.cgroup2.memory.high`:                true,
	`lxc.cgroup2.memory.swap.max`:            true,
	`lxc.cgroup.cpuset.cpus`:                 true,
	`lxc.cgroup.memory.limit_in_bytes`:       true,
	`lxc.cgroup.memory.memsw.limit_in_bytes`: true,
}

// readResourceSpec 读取容器 config 中的 CPU / 内存规格。
func readResourceSpec(cfg containerConfig) resourceSpec {
	return resourceSpec{
		CPUCores:    cpuCoresFromConfig(cfg),
		MemoryBytes: cfg.memoryLimit(),
		SwapBytes:   memorySwapLimit(cfg),
	}
}

func cpuCoresFromConfig(cfg containerConfig) int {
	for _, key := range []string{`lxc.cgroup2.cpuset.cpus`, `lxc.cgroup.cpuset.cpus`} {
		if expression := strings.TrimSpace(cfg.values[key]); strings.Compare(expression, ``) != 0 {
			return countCPUSet(expression)
		}
	}
	return 0
}

func memorySwapLimit(cfg containerConfig) int64 {
	for _, key := range []string{`lxc.cgroup2.memory.swap.max`, `lxc.cgroup.memory.memsw.limit_in_bytes`} {
		raw := strings.TrimSpace(cfg.values[key])
		if strings.Compare(raw, ``) == 0 {
			continue
		}
		if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n > 0 {
			return n
		}
		if n := parseLXCSize(raw); n > 0 {
			return n
		}
	}
	return 0
}

// resourceLabels 把规格写入容器 Labels，供列表 / 详情直接读取。
func resourceLabels(spec resourceSpec) map[string]string {
	labels := map[string]string{}
	if spec.CPUCores > 0 {
		labels[containerdata.LabelLXCCPUCores] = strconv.Itoa(spec.CPUCores)
	}
	if spec.MemoryBytes > 0 {
		labels[containerdata.LabelLXCMemoryBytes] = strconv.FormatInt(spec.MemoryBytes, 10)
	}
	if spec.SwapBytes > 0 {
		labels[containerdata.LabelLXCMemorySwapBytes] = strconv.FormatInt(spec.SwapBytes, 10)
	}
	return labels
}

// containerLabels 汇总资源规格与启动策略，供列表 / 详情读取。
func containerLabels(cfg containerConfig) map[string]string {
	labels := resourceLabels(readResourceSpec(cfg))
	for k, v := range startupLabels(cfg) {
		labels[k] = v
	}
	return labels
}

// rewriteResourceConfig 修改容器 config 的 CPU / 内存规格。
func rewriteResourceConfig(name string, spec resourceSpec) error {
	path := filepath.Join(lxcPath(), name, `config`)
	// #nosec G304 -- 固定 LXC 目录与已校验容器名拼接。
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := make([]string, 0, 64)
	for _, line := range strings.Split(string(b), "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, `#`) || strings.Compare(trim, ``) == 0 {
			lines = append(lines, line)
			continue
		}
		key, _, ok := strings.Cut(trim, `=`)
		if ok && resourceConfigKeys[strings.TrimSpace(key)] {
			continue
		}
		lines = append(lines, line)
	}
	lines = append(lines, resourceConfigLines(spec)...)
	data := strings.Join(lines, "\n")
	if !strings.HasSuffix(data, "\n") {
		data += "\n"
	}
	// #nosec G306 G703 -- LXC 配置固定 0640，路径由已校验容器名拼接。
	return os.WriteFile(path, []byte(data), 0o640)
}

func resourceConfigLines(spec resourceSpec) []string {
	lines := []string{}
	if spec.CPUCores > 0 {
		lines = append(lines, `lxc.cgroup2.cpuset.cpus = `+allocateCPUSet(spec.CPUCores))
	}
	if spec.MemoryBytes > 0 {
		lines = append(lines,
			`lxc.cgroup2.memory.max = `+strconv.FormatInt(spec.MemoryBytes, 10),
			`lxc.cgroup2.memory.high = `+strconv.FormatInt(spec.MemoryBytes*99/100, 10),
		)
	}
	if spec.SwapBytes > 0 {
		lines = append(lines, `lxc.cgroup2.memory.swap.max = `+strconv.FormatInt(spec.SwapBytes, 10))
	}
	return lines
}

// countCPUSet 统计 cpuset 表达式中的逻辑核数量（如 0-3,8 = 5）。
func countCPUSet(expression string) int {
	total := 0
	for _, part := range strings.Split(expression, `,`) {
		part = strings.TrimSpace(part)
		if strings.Compare(part, ``) == 0 {
			continue
		}
		lo, hi, rangeOK := strings.Cut(part, `-`)
		if !rangeOK {
			total++
			continue
		}
		start, err1 := strconv.Atoi(strings.TrimSpace(lo))
		end, err2 := strconv.Atoi(strings.TrimSpace(hi))
		if err1 != nil || err2 != nil || end < start {
			continue
		}
		total += end - start + 1
	}
	return total
}

// allocateCPUSet 从宿主机允许的 cpuset 中取前 n 个逻辑核，生成连续表达式。
func allocateCPUSet(n int) string {
	if n <= 0 {
		return ``
	}
	allowed := availableCPUSet()
	ids := expandCPUSet(allowed)
	if len(ids) == 0 {
		if n > runtime.NumCPU() {
			n = runtime.NumCPU()
		}
		return `0-` + strconv.Itoa(n-1)
	}
	if n > len(ids) {
		n = len(ids)
	}
	return compressCPUIds(ids[:n])
}

func availableCPUSet() string {
	// #nosec G304 -- 固定 cgroup2 根下的 cpuset 有效范围。
	if b, err := os.ReadFile(`/sys/fs/cgroup/cpuset.cpus.effective`); err == nil {
		return strings.TrimSpace(string(b))
	}
	return ``
}

func expandCPUSet(expression string) []int {
	ids := []int{}
	for _, part := range strings.Split(expression, `,`) {
		part = strings.TrimSpace(part)
		if strings.Compare(part, ``) == 0 {
			continue
		}
		lo, hi, rangeOK := strings.Cut(part, `-`)
		if !rangeOK {
			if id, err := strconv.Atoi(part); err == nil {
				ids = append(ids, id)
			}
			continue
		}
		start, err1 := strconv.Atoi(strings.TrimSpace(lo))
		end, err2 := strconv.Atoi(strings.TrimSpace(hi))
		if err1 != nil || err2 != nil || end < start {
			continue
		}
		for id := start; id <= end; id++ {
			ids = append(ids, id)
		}
	}
	return ids
}

func compressCPUIds(ids []int) string {
	if len(ids) == 0 {
		return ``
	}
	parts := []string{}
	start, prev := ids[0], ids[0]
	for _, id := range ids[1:] {
		if id == prev+1 {
			prev = id
			continue
		}
		parts = append(parts, cpuRange(start, prev))
		start, prev = id, id
	}
	parts = append(parts, cpuRange(start, prev))
	return strings.Join(parts, `,`)
}

func cpuRange(start, end int) string {
	if start == end {
		return strconv.Itoa(start)
	}
	return strconv.Itoa(start) + `-` + strconv.Itoa(end)
}

// resourceHostConfig 把 LXC 资源规格映射到 Docker HostConfig，兼容通用详情视图。
func resourceHostConfig(cfg containerConfig) *mobycontainer.HostConfig {
	spec := readResourceSpec(cfg)
	return &mobycontainer.HostConfig{
		NetworkMode: `bridge`,
		Memory:      spec.MemoryBytes,
		MemorySwap:  spec.SwapBytes,
		NanoCPUs:    int64(spec.CPUCores) * 1e9,
		CpusetCpus:  allocateCPUSet(spec.CPUCores),
	}
}
