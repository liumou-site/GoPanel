// export_resources.go CPU / 内存限制的 compose 转换与通用格式化工具。
package container

import (
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/moby/moby/api/types/container"
)

// buildResources 转换 CPU / 内存限制：
// compose v2 用 deploy.resources.limits.cpus / memory 表达，
// 旧版 docker run 语义的 cpu_shares / cpu_period / cpu_quota 与 mem_limit 同步保留一份，
// 两者同时存在时以 deploy 为准（compose 规范行为）。
func buildResources(hc *container.HostConfig) (deploy *ComposeDeploy, shares, period, quota int64, cpuset, memLimit, memReserve, memSwap string) {
	r := hc.Resources
	shares, period, quota, cpuset = r.CPUShares, r.CPUPeriod, r.CPUQuota, r.CpusetCpus
	limits := &ComposeResourceLimits{}
	if r.NanoCPUs > 0 {
		limits.CPUs = trimFloat(float64(r.NanoCPUs)/1e9, 3)
	}
	if r.Memory > 0 {
		limits.Memory = byteSize(r.Memory)
	}
	if strings.Compare(limits.CPUs, ``) != 0 || strings.Compare(limits.Memory, ``) != 0 {
		deploy = &ComposeDeploy{Resources: &ComposeResources{Limits: limits}}
	}
	if r.Memory > 0 {
		memLimit = byteSize(r.Memory)
	}
	if r.MemoryReservation > 0 {
		memReserve = byteSize(r.MemoryReservation)
	}
	if r.MemorySwap > 0 && r.MemorySwap != r.Memory {
		memSwap = byteSize(r.MemorySwap)
	}
	if r.OomKillDisable != nil && *r.OomKillDisable {
		// OOM 禁用无法在 compose 短语法表达，交由 deploy 侧提示
		_ = r.OomKillDisable
	}
	return deploy, shares, period, quota, cpuset, memLimit, memReserve, memSwap
}

// nonDefaultContainerMode 过滤默认值（default / private）——compose 中无需显式声明。
func nonDefaultContainerMode(mode string) string {
	switch strings.ToLower(mode) {
	case ``, `default`, `private`:
		return ``
	default:
		return mode
	}
}

// addrStrings 把 netip.Addr 列表转为字符串列表（跳过非法值）。
func addrStrings(addrs []netip.Addr) []string {
	if len(addrs) == 0 {
		return nil
	}
	out := make([]string, 0, len(addrs))
	for _, a := range addrs {
		if a.IsValid() {
			out = append(out, a.String())
		}
	}
	return out
}

// byteSize 把字节数转为 compose 可读的容量字符串（GiB/MiB/KiB/B）。
func byteSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf(`%dB`, n)
	}
	units := []string{`KiB`, `MiB`, `GiB`, `TiB`}
	value := float64(n)
	idx := -1
	for value >= unit && idx < len(units)-1 {
		value /= unit
		idx++
	}
	return trimFloat(value, 2) + units[idx] // #nosec G602 -- n < unit 已提前返回，循环至少执行一次，idx >= 0
}

// trimFloat 输出去掉多余小数位的数字字符串。
func trimFloat(v float64, precision int) string {
	s := fmt.Sprintf(`%.*f`, precision, v)
	s = strings.TrimRight(s, `0`)
	return strings.TrimSuffix(s, `.`)
}

// durationSeconds 把秒数转 Go duration 字符串（用于 stop_grace_period 之外的场景）。
func durationSeconds(seconds int) string {
	return (time.Duration(seconds) * time.Second).String()
}
