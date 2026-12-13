// resources.go LXC 容器 CPU / 内存规格查询与热更新。
//
// 运行中的容器通过 lxc-cgroup 直接更新 cgroup，停机容器只写 config；下一次
// 启动由 LXC 重新应用。规格只支持当前项目使用的 cgroup2 键，与创建流程一致。
package lxcapi

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"time"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
)

// InspectContainerResource 读取 LXC 容器的 CPU / 内存规格与当前使用量。
func InspectContainerResource(name string) (containerdata.LXCResourceInfo, error) {
	name = strings.TrimSpace(name)
	if !validContainerName(name) {
		return containerdata.LXCResourceInfo{}, fmt.Errorf(`容器名非法`)
	}
	exists, err := containerExists(name)
	if err != nil {
		return containerdata.LXCResourceInfo{}, err
	}
	if !exists {
		return containerdata.LXCResourceInfo{}, fmt.Errorf(`容器不存在: %s`, name)
	}
	cfg := readContainerConfig(name)
	spec := readResourceSpec(cfg)
	_, running, _, _ := containerState(name)
	snap, hasSnap := readContainerCgroupSnapshot(name)
	if hasSnap {
		if spec.MemoryBytes == 0 && snap.MemoryMax > 0 {
			spec.MemoryBytes = int64(snap.MemoryMax) // #nosec G115 -- cgroup 上限远小于 int64
		}
		if spec.SwapBytes == 0 && snap.SwapMax > 0 {
			spec.SwapBytes = int64(snap.SwapMax) // #nosec G115 -- cgroup 上限远小于 int64
		}
		if spec.CPUCores == 0 && snap.CPUCores > 0 {
			// 外部创建的容器可能直接在 cgroup 上限制 cpuset，config 里未必有记录。
			spec.CPUCores = snap.CPUCores
		}
	}
	info := containerdata.LXCResourceInfo{
		Name: name, CPUCores: spec.CPUCores, MemoryLimitBytes: spec.MemoryBytes,
		SwapLimitBytes: spec.SwapBytes, HostCPUs: runtime.NumCPU(),
		HostMemoryBytes: int64(hostMemoryBytes()), // #nosec G115 -- 宿主内存远小于 int64 上限
		CgroupVersion:   cgroupVersion(), Running: running,
	}
	if hasSnap {
		info.MemoryUsageBytes = int64(snap.MemoryCurrent) // #nosec G115 -- 内存占用远小于 int64
		if spec.MemoryBytes > 0 {
			info.MemoryUsagePercent = roundResourcePercent(float64(snap.MemoryCurrent) / float64(spec.MemoryBytes) * 100)
		}
		info.CPUUsagePercent = cpuPercentFromSample(name, snap.CPUTotalUsec)
	} else if !running {
		forgetCgroupSample(name)
	}
	return info, nil
}

// UpdateContainerResource 调整 LXC 容器 CPU / 内存规格。
func UpdateContainerResource(opt containerdata.LXCResourceUpdate) (containerdata.LXCResourceInfo, error) {
	name := strings.TrimSpace(opt.Name)
	if !validContainerName(name) {
		return containerdata.LXCResourceInfo{}, fmt.Errorf(`容器名非法`)
	}
	if err := validateResourceUpdate(opt); err != nil {
		return containerdata.LXCResourceInfo{}, err
	}
	exists, err := containerExists(name)
	if err != nil {
		return containerdata.LXCResourceInfo{}, err
	}
	if !exists {
		return containerdata.LXCResourceInfo{}, fmt.Errorf(`容器不存在: %s`, name)
	}
	_, running, _, _ := containerState(name)
	if running && opt.MemoryLimitBytes > 0 {
		if snap, ok := readContainerCgroupSnapshot(name); ok {
			// 内存上限不能低于当前占用加上回收余量，否则内核会拒绝写入。
			current := int64(snap.MemoryCurrent) // #nosec G115 -- 内存占用远小于 int64
			if current+8<<20 > opt.MemoryLimitBytes {
				return containerdata.LXCResourceInfo{}, fmt.Errorf(
					`目标内存 %s 低于当前使用量 %s（需预留至少 8 MiB）`,
					formatResourceBytes(opt.MemoryLimitBytes), formatResourceBytes(current))
			}
		}
	}
	spec := resourceSpec{CPUCores: opt.CPUCores, MemoryBytes: opt.MemoryLimitBytes, SwapBytes: opt.SwapLimitBytes}
	if err := rewriteResourceConfig(name, spec); err != nil {
		return containerdata.LXCResourceInfo{}, fmt.Errorf(`写入资源规格失败: %w`, err)
	}
	if running {
		if err := applyRuntimeResource(name, spec); err != nil {
			return containerdata.LXCResourceInfo{}, fmt.Errorf(`规格已保存到配置，运行中 cgroup 更新失败: %w`, err)
		}
	} else {
		forgetCgroupSample(name)
	}
	return InspectContainerResource(name)
}

func validateResourceUpdate(opt containerdata.LXCResourceUpdate) error {
	if opt.CPUCores < 0 || opt.CPUCores > runtime.NumCPU() {
		return fmt.Errorf(`CPU 核数须在 0-%d 之间（0 表示不限）`, runtime.NumCPU())
	}
	if opt.MemoryLimitBytes < 0 {
		return fmt.Errorf(`内存上限不能为负数`)
	}
	if opt.MemoryLimitBytes > 0 && opt.MemoryLimitBytes < 32<<20 {
		return fmt.Errorf(`内存不能小于 32 MiB`)
	}
	host := int64(hostMemoryBytes()) // #nosec G115 -- 宿主内存远小于 int64 上限
	if host > 0 && opt.MemoryLimitBytes > host {
		return fmt.Errorf(`内存上限不能超过宿主机总内存 %s`, formatResourceBytes(host))
	}
	if opt.SwapLimitBytes < 0 {
		return fmt.Errorf(`swap 上限不能为负数`)
	}
	return nil
}

func applyRuntimeResource(name string, spec resourceSpec) error {
	cpuSet := allocateCPUSet(spec.CPUCores)
	if strings.Compare(cpuSet, ``) == 0 {
		cpuSet = availableCPUSet()
	}
	if strings.Compare(cpuSet, ``) != 0 {
		if err := setContainerCgroup(name, `cpuset.cpus`, cpuSet); err != nil {
			return err
		}
	}
	memoryMax, memoryHigh := `max`, `max`
	if spec.MemoryBytes > 0 {
		memoryMax = strconv.FormatInt(spec.MemoryBytes, 10)
		memoryHigh = strconv.FormatInt(spec.MemoryBytes*99/100, 10)
	}
	if err := setContainerCgroup(name, `memory.max`, memoryMax); err != nil {
		return err
	}
	if err := setContainerCgroup(name, `memory.high`, memoryHigh); err != nil {
		return err
	}
	swapMax := `max`
	if spec.SwapBytes > 0 {
		swapMax = strconv.FormatInt(spec.SwapBytes, 10)
	}
	return setContainerCgroup(name, `memory.swap.max`, swapMax)
}

func setContainerCgroup(name, key, value string) error {
	if _, err := runLXCTimeout(`cgroup`, 10*time.Second, `-n`, name, key, value); err != nil {
		return fmt.Errorf(`设置 %s 失败: %w`, key, err)
	}
	return nil
}

func roundResourcePercent(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}

func formatResourceBytes(v int64) string {
	if v < 1024*1024 {
		return strconv.FormatInt(v, 10) + ` B`
	}
	return strconv.FormatInt(v/(1024*1024), 10) + ` MiB`
}
