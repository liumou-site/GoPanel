// temps.go 温度采集（CPU / 磁盘 / 内存）。
//
// 数据来源与优先级：
//   - /sys/class/hwmon/hwmon*：CPU（k10temp / coretemp / Tctl / Tdie）、
//     NVMe 磁盘（芯片名 nvme）、SATA 磁盘（drivetemp 内核模块）、
//     内存（jc42 / spd5118 等 DIMM 温度传感器，仅部分服务器内存条有）；
//   - /sys/class/thermal/thermal_zone*：兜底的 CPU 温度（cpu_thermal /
//     x86_pkg_temp 等，常见于 ARM 与部分 x86）；
//   - smartctl：hwmon 未覆盖的 SATA 磁盘回退方案（存在该命令时）。
//     exec 开销高，结果独立缓存 5 分钟并异步刷新，绝不阻塞指标采集锁。
//
// 全部来源都读不到时 Available=false，前端隐藏温度卡片；
// 无温度传感器（如虚拟化环境未透传 /sys/class/hwmon）时同样优雅降级，不影响其他指标。
package sysinfo

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// tempsCacheTTL hwmon/thermal 温度缓存时长（温度变化慢，无需随指标每 2s 重扫）
const tempsCacheTTL = 15 * time.Second

// smartctlCacheTTL smartctl 磁盘温度缓存时长（exec 开销高）
const smartctlCacheTTL = 5 * time.Minute

// smartctlTimeout 单块磁盘 smartctl 执行超时
const smartctlTimeout = 5 * time.Second

// 可替换的采集根目录（测试注入用）
var (
	hwmonRoot    = `/sys/class/hwmon`
	thermalRoot  = `/sys/class/thermal`
	smartctlPath = `smartctl` // PATH 中查找
)

// Temps 温度采集结果
type Temps struct {
	CPU       *TempSensor   `json:"cpu"`        // CPU 温度（未采集到为 nil）
	Memory    []*TempSensor `json:"memory"`     // 内存（DIMM）温度，普通机器通常为空
	Disks     []*DiskTemp   `json:"disks"`      // 磁盘温度（按设备）
	Available bool          `json:"available"`  // 是否采集到任一温度
	UpdatedAt int64         `json:"updated_at"` // 采集时间（Unix 秒）
}

// TempSensor 单个温度传感器读数
type TempSensor struct {
	Label   string  `json:"label"`   // 传感器名称（如 Tctl / nvme0）
	Celsius float64 `json:"celsius"` // 摄氏度
}

// DiskTemp 单块磁盘的温度
type DiskTemp struct {
	Device  string  `json:"device"`  // 设备名（nvme0 / sda）
	Celsius float64 `json:"celsius"` // 摄氏度
	Source  string  `json:"source"`  // 数据来源：hwmon / smartctl
}

// cpuTempPriority CPU 温度传感器匹配关键字（按优先级，小写包含匹配；
// k10temp / coretemp 等专用芯片传感器优先于 thermal zone 的通用名）
var cpuTempPriority = []string{
	`tctl`, `tdie`, `package id 0`, `package id`, `k10temp`, `coretemp`,
	`x86_pkg_temp`, `cpu_thermal`, `cpu-therm`, `cpu`,
}

// memoryTempChips 内存温度传感器芯片名 / 标签关键字
var memoryTempKeywords = []string{`jc42`, `spd5118`, `ee1004`, `dimm`, `memory`, `ram`}

// collectTemps 采集温度（带缓存；调用方为指标采集，独立锁避免阻塞）
func (s *Service) collectTemps() *Temps {
	s.tempsMu.Lock()
	defer s.tempsMu.Unlock()
	if s.temps != nil && time.Since(s.tempsAt) < tempsCacheTTL {
		return s.temps
	}
	temps := collectHwmonTemps(hwmonRoot, thermalRoot)
	// hwmon 未覆盖的 SATA 磁盘回退 smartctl（走独立长缓存）
	covered := map[string]struct{}{}
	for _, d := range temps.Disks {
		covered[d.Device] = struct{}{}
	}
	for device, temp := range s.smartTemps() {
		if _, ok := covered[device]; !ok {
			temps.Disks = append(temps.Disks, &DiskTemp{Device: device, Celsius: temp.Celsius, Source: `smartctl`})
		}
	}
	sortDisks(temps.Disks)
	temps.Available = temps.CPU != nil || len(temps.Memory) > 0 || len(temps.Disks) > 0
	temps.UpdatedAt = time.Now().Unix()
	s.temps = temps
	s.tempsAt = time.Now()
	return temps
}

// collectHwmonTemps 扫描 hwmon 与 thermal zone，归类出 CPU / 内存 / 磁盘温度
func collectHwmonTemps(hwmonDir, thermalDir string) *Temps {
	type sensor struct {
		chip    string  // hwmon 芯片名（如 k10temp / nvme / jc42）
		label   string  // tempX_label（无标签时取芯片名）
		celsius float64 // 温度（摄氏度，由 sysfs 毫摄氏度值换算）
		device  string  // 关联设备名（device 链接目标，nvme0 / sda）
		isZone  bool    // 是否来自 thermal_zone
	}
	var sensors []sensor

	entries, err := os.ReadDir(hwmonDir)
	if err == nil {
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			dir := filepath.Join(hwmonDir, entry.Name())
			chip := strings.ToLower(readSysFile(filepath.Join(dir, `name`)))
			device := deviceOf(dir)
			for i := 1; i <= 16; i++ {
				raw := readSysFile(filepath.Join(dir, `temp`+strconv.Itoa(i)+`_input`))
				if raw == `` {
					continue
				}
				millidegrees, convErr := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
				if convErr != nil {
					continue
				}
				label := readSysFile(filepath.Join(dir, `temp`+strconv.Itoa(i)+`_label`))
				if label == `` {
					label = chip
				}
				sensors = append(sensors, sensor{
					chip:    chip,
					label:   label,
					celsius: float64(millidegrees) / 1000,
					device:  device,
				})
			}
		}
	}
	// thermal zone：temp 单位同样是毫摄氏度，type 即标签
	zones, err := os.ReadDir(thermalDir)
	if err == nil {
		for _, entry := range zones {
			if !entry.IsDir() {
				continue
			}
			dir := filepath.Join(thermalDir, entry.Name())
			raw := readSysFile(filepath.Join(dir, `temp`))
			if raw == `` {
				continue
			}
			millidegrees, convErr := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
			if convErr != nil {
				continue
			}
			zoneType := readSysFile(filepath.Join(dir, `type`))
			sensors = append(sensors, sensor{
				chip:    strings.ToLower(zoneType),
				label:   zoneType,
				celsius: float64(millidegrees) / 1000,
				isZone:  true,
			})
		}
	}

	temps := &Temps{}
	// CPU：按关键字优先级取首个命中
	for _, keyword := range cpuTempPriority {
		for _, sn := range sensors {
			if strings.Contains(strings.ToLower(sn.label), keyword) ||
				(sn.label == sn.chip && strings.Contains(sn.chip, keyword)) {
				temps.CPU = &TempSensor{Label: displayTempLabel(sn.label, sn.device), Celsius: sn.celsius}
				break
			}
		}
		if temps.CPU != nil {
			break
		}
	}
	// 内存：DIMM 传感器芯片或标签命中
	for _, sn := range sensors {
		matched := false
		for _, keyword := range memoryTempKeywords {
			if strings.Contains(sn.chip, keyword) || strings.Contains(strings.ToLower(sn.label), keyword) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		// 避免把标签含 cpu 的传感器误归内存（关键字不重叠，双保险）
		if strings.Contains(strings.ToLower(sn.label), `cpu`) {
			continue
		}
		temps.Memory = append(temps.Memory, &TempSensor{Label: displayTempLabel(sn.label, sn.device), Celsius: sn.celsius})
	}
	// 磁盘：nvme / drivetemp 芯片，取关联设备名
	for _, sn := range sensors {
		if sn.chip != `nvme` && sn.chip != `drivetemp` {
			continue
		}
		if sn.device == `` {
			continue
		}
		temps.Disks = append(temps.Disks, &DiskTemp{Device: sn.device, Celsius: sn.celsius, Source: `hwmon`})
	}
	sortDisks(temps.Disks)
	temps.Available = temps.CPU != nil || len(temps.Memory) > 0 || len(temps.Disks) > 0
	return temps
}

// displayTempLabel 组合展示标签（有设备名时附加以便区分多块盘）
func displayTempLabel(label, device string) string {
	label = strings.TrimSpace(label)
	if device != `` && !strings.EqualFold(label, device) {
		return device + ` ` + label
	}
	return label
}

// deviceOf hwmon 目录关联的设备名（device 符号链接目标 basename）
func deviceOf(hwmonDir string) string {
	target, err := os.Readlink(filepath.Join(hwmonDir, `device`))
	if err != nil {
		return ``
	}
	return filepath.Base(strings.TrimSpace(target))
}

// readSysFile 读取 sysfs 小文件（失败返回空串）
func readSysFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ``
	}
	return strings.TrimSpace(string(data))
}

// sortDisks 磁盘温度按设备名排序（保证输出稳定）
func sortDisks(disks []*DiskTemp) {
	sort.Slice(disks, func(i, j int) bool { return disks[i].Device < disks[j].Device })
}
