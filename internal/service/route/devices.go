// devices.go 网卡与地址采集（供路由表单选择出口网卡）。
package route

import (
	"encoding/json"
	"os"
	"sort"
	"strings"

	routedata "cnb.cool/liumou178/GoPanel/internal/model/route"
	"cnb.cool/liumou178/GoPanel/internal/pkg/pathguard"
)

// Devices 网卡清单（含地址与默认出口标记）。
func (s *Service) Devices() []*routedata.Device {
	names := s.deviceNames()
	defaultDev := s.defaultDevice()
	out := make([]*routedata.Device, 0, len(names))
	for _, entry := range names {
		out = append(out, &routedata.Device{
			Name:    entry.Name,
			Up:      entry.Up,
			Address: s.deviceAddresses(entry.Name),
			Default: strings.Compare(entry.Name, defaultDev) == 0,
		})
	}
	return out
}

// defaultDevice 默认出口网卡（IPv4 默认路由所在网卡，取不到则为空）。
func (s *Service) defaultDevice() string {
	routes := s.listFamily(`ipv4`, routedata.TableMain)
	for _, r := range routes {
		if strings.Compare(r.Destination, `default`) == 0 && strings.Compare(r.Device, ``) != 0 {
			return r.Device
		}
	}
	return ``
}

// deviceNames 读取网卡名与 UP 状态（/sys/class/net，纯文件读取，不依赖 ip 命令）。
func (s *Service) deviceNames() []deviceEntry {
	entries, err := os.ReadDir(pathguard.Dir(pathguard.DirSys) + `/class/net`)
	if err != nil {
		return nil
	}
	out := make([]deviceEntry, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		up := readSysFlag(sysNetPath(`/class/net/` + name + `/operstate`))
		out = append(out, deviceEntry{Name: name, Up: up})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// deviceEntry 网卡名与运行状态。
type deviceEntry struct {
	Name string // 网卡名
	Up   bool   // 是否 UP
}

// sysNetPath 拼接 /sys 下的固定路径（入参一律是内部常量，无外部注入面）。
func sysNetPath(sub string) string {
	return pathguard.Dir(pathguard.DirSys) + sub
}

// procSysPath 拼接 /proc/sys 下的固定路径（入参一律是内部常量，无外部注入面）。
func procSysPath(sub string) string {
	return pathguard.Dir(pathguard.DirProc) + `/sys` + sub
}

// readSysFlag 读取 operstate（up / unknown / down）。
// 入参一律由 sysNetPath 从内部常量拼出，不含外部输入，无遍历面（G304 例外）。
func readSysFlag(path string) bool {
	data, err := os.ReadFile(path) // #nosec G304 -- 路径由内部常量派生，无外部输入
	if err != nil {
		return false
	}
	return strings.Compare(strings.TrimSpace(string(data)), `up`) == 0
}

// deviceAddresses 读取网卡已配置的地址（IPv4 + IPv6，含前缀）。
func (s *Service) deviceAddresses(name string) []string {
	out := make([]string, 0, 4)
	for _, flag := range []string{`-4`, `-6`} {
		raw, err := s.exec().Output(`ip`, flag, `-j`, `addr`, `show`, `dev`, name)
		if err != nil {
			continue
		}
		out = append(out, parseAddresses(raw)...)
	}
	return out
}

// ipAddr `ip -j addr show` 的单个元素。
type ipAddr struct {
	AddrInfo []struct {
		Local     string `json:"local"`
		PrefixLen int    `json:"prefixlen"`
	} `json:"addr_info"`
}

// parseAddresses 解析地址列表（形如 192.168.1.10/24）。
func parseAddresses(raw string) []string {
	raw = strings.TrimSpace(raw)
	if strings.Compare(raw, ``) == 0 || strings.Compare(raw, `[]`) == 0 {
		return nil
	}
	var items []ipAddr
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil
	}
	out := make([]string, 0, 4)
	for _, item := range items {
		for _, info := range item.AddrInfo {
			if strings.Compare(info.Local, ``) == 0 {
				continue
			}
			out = append(out, info.Local+`/`+itoa(info.PrefixLen))
		}
	}
	return out
}

// ipForwardEnabled 内核 IPv4 转发开关（读 /proc，不依赖 sysctl 命令）。
func (s *Service) ipForwardEnabled() bool {
	return strings.Compare(readProcValue(procSysPath(`/net/ipv4/ip_forward`)), `1`) == 0
}

// rpFilterMode 反向路径过滤模式（all 的取值：0 关闭 / 1 严格 / 2 宽松）。
func (s *Service) rpFilterMode() string {
	switch readProcValue(procSysPath(`/net/ipv4/conf/all/rp_filter`)) {
	case `0`:
		return `off`
	case `1`:
		return `strict`
	case `2`:
		return `loose`
	}
	return ``
}

// readProcValue 读取 /proc/sys 下的单值文件。
// 入参一律由 procSysPath 从内部常量拼出，不含外部输入，无遍历面（G304 例外）。
func readProcValue(path string) string {
	data, err := os.ReadFile(path) // #nosec G304 -- 路径由内部常量派生，无外部输入
	if err != nil {
		return ``
	}
	return strings.TrimSpace(string(data))
}

// sortRules 排序：默认路由优先，其次按表、目标网段、网关。
func sortRules(list []*routedata.Rule) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if (strings.Compare(a.Destination, `default`) == 0) != (strings.Compare(b.Destination, `default`) == 0) {
			return strings.Compare(a.Destination, `default`) == 0
		}
		if strings.Compare(a.Table, b.Table) != 0 {
			return a.Table < b.Table
		}
		if strings.Compare(a.Destination, b.Destination) != 0 {
			return a.Destination < b.Destination
		}
		return a.Gateway < b.Gateway
	})
}
