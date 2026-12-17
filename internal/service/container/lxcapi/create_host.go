package lxcapi

// create_host.go 预检用到的宿主机资源探测：CPU、内存、磁盘与桥接口。
//
// 与 create_preflight.go 分开：那里是“判定规则”，这里是“读什么数据”，
// 规则改动频繁、数据来源很稳定，分开更清楚。

import (
	"bufio"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// hostCapacity 读取宿主机 CPU、内存、swap 与指定存储目录所在文件系统的可用空间。
func hostCapacity(diskDir string) HostCapacity {
	total, avail, swap := memInfo()
	dir := strings.TrimSpace(diskDir)
	if strings.Compare(dir, ``) == 0 {
		dir = lxcDiskRoot()
	}
	cap := HostCapacity{
		CPUs:           cpuCount(),
		MemTotalMB:     int(total / 1024 / 1024),
		MemAvailMB:     int(avail / 1024 / 1024),
		SwapAvailMB:    int(swap / 1024 / 1024),
		DiskFreeMB:     int(hostPathFreeBytes(dir) / 1024 / 1024),
		DiskDir:        filepath.Clean(dir),
		DefaultDiskDir: lxcDiskRoot(),
		Bridge:         defaultBridge(),
		NoNewPrivs:     noNewPrivsEnabled(),
	}
	return cap
}

// hostPathFreeBytes 返回目标路径所在文件系统的可用空间；目录尚未创建时
// 逐级向上找到最近的已存在目录，避免预检看不到数据盘的真实剩余容量。
func hostPathFreeBytes(path string) int64 {
	clean := filepath.Clean(strings.TrimSpace(path))
	if !filepath.IsAbs(clean) {
		return 0
	}
	for {
		if info, err := os.Stat(clean); err == nil && info.IsDir() {
			return diskFreeBytes(clean)
		}
		parent := filepath.Dir(clean)
		if strings.Compare(parent, clean) == 0 {
			return 0
		}
		clean = parent
	}
}

// memInfo 返回 MemTotal / MemAvailable / SwapFree（字节）。
func memInfo() (total, avail, swap int64) {
	f, err := os.Open(`/proc/meminfo`)
	if err != nil {
		return 0, 0, 0
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		kib, _ := strconv.ParseInt(fields[1], 10, 64)
		switch strings.TrimSuffix(fields[0], `:`) {
		case `MemTotal`:
			total = kib * 1024
		case `MemAvailable`:
			avail = kib * 1024
		case `SwapFree`:
			swap = kib * 1024
		}
	}
	return total, avail, swap
}

// diskFreeBytes 返回目录所在文件系统的可用字节；失败返回 0。
func diskFreeBytes(path string) int64 {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0
	}
	// 先按无符号相乘并在转换前夹紧，避免超大文件系统溢出成负数。
	free := uint64(st.Bavail) * uint64(st.Bsize) // #nosec G115 -- statfs 计数恒为非负，转换后立即夹紧。
	if free > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(free)
}

// noNewPrivsEnabled 读取当前进程的 NoNewPrivs 标志。
// LXC 在特权容器启动时需要写 /proc/<pid>/attr/exec 切换 AppArmor profile；
// 该进程若带 NoNewPrivs=1，内核会以 EPERM 拒绝切换，容器无法启动。
func noNewPrivsEnabled() bool {
	b, err := os.ReadFile(`/proc/self/status`)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(b), "\n") {
		if !strings.HasPrefix(line, `NoNewPrivs:`) {
			continue
		}
		fields := strings.Fields(line)
		return len(fields) >= 2 && strings.Compare(fields[1], `1`) == 0
	}
	return false
}

// bridgeExists 判断宿主机是否存在指定桥/网卡接口。
func bridgeExists(name string) bool {
	if strings.Compare(name, ``) == 0 {
		return false
	}
	_, err := os.Stat(filepath.Join(`/sys/class/net`, name))
	return err == nil
}

// isLinuxBridge 判断指定接口是否为 Linux 桥。
func isLinuxBridge(name string) bool {
	if strings.Compare(name, ``) == 0 {
		return false
	}
	_, err := os.Stat(filepath.Join(`/sys/class/net`, name, `bridge`))
	return err == nil
}

// defaultBridge 依次探测常见桥接口，供未指定桥时补全。
func defaultBridge() string {
	for _, name := range []string{`vmbr0`, `lxcbr0`, `br0`} {
		if bridgeExists(name) {
			return name
		}
	}
	return ``
}

// applyNetworkPlan 把预检解析出的网卡类型与桥回写到创建参数，
// 确保配置写入与网络准备使用同一个桥（Network 未配置时预检已补默认值）。
func applyNetworkPlan(o *CreateContainerOptions, plan PreflightPlan) {
	if o.Network == nil {
		return
	}
	o.Network.LinkType = plan.LinkType
	o.Network.Bridge = plan.Bridge
}

// plannedBridge 返回预检 / 创建实际使用的桥：用户指定优先，其次自动探测，
// 都没有时回落到 lxcbr0（创建阶段会补建）。
func plannedBridge(o CreateContainerOptions) string {
	if o.Network != nil && strings.Compare(o.Network.Bridge, ``) != 0 {
		return o.Network.Bridge
	}
	if bridge := defaultBridge(); strings.Compare(bridge, ``) != 0 {
		return bridge
	}
	return DefaultLXCBridge
}

// staticIPInUse 在已有容器配置里查找是否已占用该静态地址，返回占用的容器名。
func staticIPInUse(ip string) string {
	if strings.Compare(ip, ``) == 0 {
		return ``
	}
	names, err := listNames(true)
	if err != nil {
		return ``
	}
	for _, name := range names {
		cfg := readContainerConfig(name)
		for _, net := range cfg.nets {
			addr := strings.TrimSpace(net[`ipv4.address`])
			if strings.Compare(addr, ``) == 0 {
				continue
			}
			if strings.HasPrefix(addr, ip+`/`) || strings.Compare(addr, ip) == 0 {
				return name
			}
		}
	}
	return ``
}
