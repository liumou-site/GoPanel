// Package sysinfo 宿主机运行环境与实时性能指标采集。
//
// 设计目标（供后台仪表盘展示）：
//   - 环境信息：操作系统发行版与内核、CPU 型号与核心数、主机名、
//     默认出口 IP 与网卡地址、运行环境、开机与启动时间；
//   - 实时指标：负载（1/5/15 分钟，已折算为百分比）、CPU 使用率、
//     内存与交换分区使用率、磁盘使用率、NVIDIA GPU（nvidia-smi）；
//   - 实现方式：纯标准库，读取 /proc 与 /etc/os-release，必要时调用
//     轻量命令（ip / df / uname），不引入 CGO；采集结果带短时缓存，
//     避免高频刷新时反复读取 /proc。
package sysinfo

// Environment 宿主机运行环境信息
type Environment struct {
	OS         string `json:"os"`          // 操作系统名称（如 Ubuntu 22.04.3 LTS）
	OSFamily   string `json:"os_family"`   // 发行版标识（如 ubuntu / centos / alpine）
	Kernel     string `json:"kernel"`      // 内核版本
	Arch       string `json:"arch"`        // CPU 架构（amd64 / arm64 ...）
	CPUModel   string `json:"cpu_model"`   // CPU 型号
	CPUCores   int    `json:"cpu_cores"`   // 逻辑核心数
	Hostname   string `json:"hostname"`    // 主机名
	DefaultIP  string `json:"default_ip"`  // 默认出口 IP（无外网时取首个非回环地址）
	DefaultNIC string `json:"default_nic"` // 出口 IP 所在网卡
	LocalIPs   []IP   `json:"local_ips"`   // 各网卡的 IPv4 地址
	BootTime   int64  `json:"boot_time"`   // 开机时间（Unix 秒）
	Uptime     int64  `json:"uptime"`      // 开机时长（秒）
	StartTime  int64  `json:"start_time"`  // 面板进程启动时间（Unix 秒）
	ProcUptime int64  `json:"proc_uptime"` // 面板运行时长（秒）
	GoVersion  string `json:"go_version"`  // 运行时版本
}

// IP 网卡地址
type IP struct {
	NIC     string `json:"nic"`     // 网卡名（lo / eth0 / ens18 ...）
	Address string `json:"address"` // IPv4 地址
	Virtual bool   `json:"virtual"` // 虚拟网卡（docker / 网桥 / 隧道等，首页默认不展示）
}

// Metrics 实时性能指标
type Metrics struct {
	Load1       float64      `json:"load1"`        // 1 分钟平均负载（原值）
	Load5       float64      `json:"load5"`        // 5 分钟平均负载（原值）
	Load15      float64      `json:"load15"`       // 15 分钟平均负载（原值）
	Load1Pct    float64      `json:"load1_pct"`    // 1 分钟负载百分比（负载/核心数，可 >100）
	Load5Pct    float64      `json:"load5_pct"`    // 5 分钟负载百分比
	Load15Pct   float64      `json:"load15_pct"`   // 15 分钟负载百分比
	CPU         Percent      `json:"cpu"`          // CPU 使用率
	Memory      Usage        `json:"memory"`       // 内存使用情况
	Swap        Usage        `json:"swap"`         // 交换分区使用情况
	Disks       []Disk       `json:"disks"`        // 各挂载点使用情况
	DiskTotal   Usage        `json:"disk_total"`   // 全部本地磁盘合计
	NetReceived uint64       `json:"net_received"` // 累计接收字节（全部非回环网卡汇总）
	NetSent     uint64       `json:"net_sent"`     // 累计发送字节（全部非回环网卡汇总）
	NetDown     float64      `json:"net_down"`     // 实时下载速率（字节/秒，基线不足时为 0）
	NetUp       float64      `json:"net_up"`       // 实时上传速率（字节/秒，基线不足时为 0）
	NICs        []NICMetrics `json:"nics"`         // 各网卡累计流量与实时速率（不含回环）
	Processes   int          `json:"processes"`    // 进程总数
	GPUs        []GPU        `json:"gpu"`          // NVIDIA GPU 指标（无 GPU / 驱动缺失时为空数组）
	Temps       *Temps       `json:"temps"`        // 温度（CPU / 磁盘 / 内存，硬件不支持时 Available=false）
	CollectedAt int64        `json:"collected_at"` // 采集时间（Unix 毫秒）
	Warnings    []string     `json:"warnings"`     // 部分指标采集失败的说明
}

// NICMetrics 单块网卡的累计流量与实时速率。
// 汇总字段 NetReceived / NetSent / NetDown / NetUp 仍保留，兼容既有调用方。
type NICMetrics struct {
	NIC      string  `json:"nic"`      // 网卡名（eth0 / ens18 / enp4s3 ...）
	Virtual  bool    `json:"virtual"`  // 虚拟网卡（docker / 网桥 / 隧道等）
	Received uint64  `json:"received"` // 累计接收字节（开机以来）
	Sent     uint64  `json:"sent"`     // 累计发送字节（开机以来）
	Down     float64 `json:"down"`     // 实时下载速率（字节/秒）
	Up       float64 `json:"up"`       // 实时上传速率（字节/秒）
}

// Percent 百分比指标（0-100，保留两位小数；不可用时 Available=false）
type Percent struct {
	Percent   float64 `json:"percent"`   // 百分比数值
	Available bool    `json:"available"` // 指标是否可用
}

// GPU 单张 NVIDIA GPU 的实时指标（数据来自 nvidia-smi）。
// 字段为 0 表示该卡不支持或驱动未返回该项（如老卡无风扇转速 / 功耗）。
type GPU struct {
	Index         int     `json:"index"`          // 卡序号（nvidia-smi 的 index）
	UUID          string  `json:"uuid"`           // 卡 UUID
	Name          string  `json:"name"`           // 型号（如 NVIDIA GeForce RTX 4090）
	DriverVersion string  `json:"driver_version"` // 驱动版本
	MemoryTotal   uint64  `json:"memory_total"`   // 显存总量（字节）
	MemoryUsed    uint64  `json:"memory_used"`    // 已用显存（字节）
	MemoryFree    uint64  `json:"memory_free"`    // 可用显存（字节）
	Utilization   float64 `json:"utilization"`    // GPU 利用率（0-100）
	MemoryUtil    float64 `json:"memory_util"`    // 显存利用率（0-100）
	Temperature   float64 `json:"temperature"`    // 温度（摄氏度）
	FanSpeed      float64 `json:"fan_speed"`      // 风扇转速（0-100，不支持时为 0）
	PowerDraw     float64 `json:"power_draw"`     // 当前功耗（瓦）
	PowerLimit    float64 `json:"power_limit"`    // 功耗上限（瓦）
	GraphicsClock float64 `json:"graphics_clock"` // 图形核心频率（MHz）
	MemoryClock   float64 `json:"memory_clock"`   // 显存频率（MHz）
}

// Usage 容量型指标
type Usage struct {
	Total     uint64  `json:"total"`     // 总量（字节，交换分区与磁盘为字节）
	Used      uint64  `json:"used"`      // 已用（字节）
	Free      uint64  `json:"free"`      // 可用（字节）
	Percent   float64 `json:"percent"`   // 使用率（0-100）
	Available bool    `json:"available"` // 指标是否可用
}

// Disk 磁盘（挂载点）使用情况
type Disk struct {
	Device string `json:"device"` // 设备名（如 /dev/vda1 或 overlay）
	Mount  string `json:"mount"`  // 挂载点
	FSType string `json:"fstype"` // 文件系统类型
	Total  uint64 `json:"total"`  // 总容量（字节）
	Used   uint64 `json:"used"`   // 已用（字节）
	Free   uint64 `json:"free"`   // 可用（字节）

	Percent   float64 `json:"percent"`   // 使用率（0-100）
	Available bool    `json:"available"` // 指标是否可用

	// RealMount 内部标记：该挂载点是否为 /proc/mounts 中的真实文件系统挂载点，
	// 用于在同一设备的多个 bind 挂载之间择优；不输出到接口（json:"-"）
	RealMount bool `json:"-"`
}

// Overview 仪表盘环境信息接口的完整返回
type Overview struct {
	Environment *Environment `json:"environment"` // 宿主机运行环境信息
	Metrics     *Metrics     `json:"metrics"`     // 实时性能指标
}

// 端口协议标识（与 /proc/net 下的文件一一对应，tcp6/udp6 单独区分便于筛选）
const (
	ProtocolTCP  = `tcp`
	ProtocolTCP6 = `tcp6`
	ProtocolUDP  = `udp`
	ProtocolUDP6 = `udp6`
)

// 监听地址族标识
const (
	FamilyIPv4 = `ipv4`
	FamilyIPv6 = `ipv6`
)

// PortProcess 监听端口关联的进程
type PortProcess struct {
	PID     int    `json:"pid"`     // 进程号
	Name    string `json:"name"`    // 进程名（/proc/<pid>/comm）
	Path    string `json:"path"`    // 进程可执行文件路径（权限不足时可能为空）
	Command string `json:"command"` // 完整命令行（/proc/<pid>/cmdline）
}

// Port 一条监听端口记录（同端口可能被多个进程持有，故进程为列表）
type Port struct {
	Protocol  string        `json:"protocol"`  // 协议：tcp / tcp6 / udp / udp6
	Address   string        `json:"address"`   // 监听地址（0.0.0.0 表示全部网卡，* 表示全部 IPv6 地址）
	Port      int           `json:"port"`      // 端口号
	Family    string        `json:"family"`    // 地址族：ipv4 / ipv6
	Processes []PortProcess `json:"processes"` // 关联进程（未关联到进程时为空数组）
}

// PortOverview 监听端口概览（列表 + 协议分布与总数统计）
type PortOverview struct {
	List      []Port         `json:"list"`      // 监听端口列表
	Total     int            `json:"total"`     // 监听项总数
	Protocols map[string]int `json:"protocols"` // 各协议监听项数量
	Stats     *PortStats     `json:"stats"`     // 汇总统计
}

// PortStats 端口统计
type PortStats struct {
	TCP       int   `json:"tcp"`          // TCP 监听项总数（含 IPv6）
	UDP       int   `json:"udp"`          // UDP 监听项总数（含 IPv6）
	IPv4      int   `json:"ipv4"`         // IPv4 监听项数量
	IPv6      int   `json:"ipv6"`         // IPv6 监听项数量
	Known     int   `json:"known"`        // 已关联到进程的监听项数量
	Unknown   int   `json:"unknown"`      // 未关联到进程的监听项数量
	Collected int64 `json:"collected_at"` // 采集时间（Unix 毫秒）
}
