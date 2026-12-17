package lxcapi

// create_preflight.go 创建前预检：把“创建后才发现失败”的常见原因提前到提交前。
//
// 参考 PVE 创建容器时的前置校验：模板/镜像可用、vmid 唯一、存储空间足够、
// 桥接口存在、内存与 CPU 不超售、静态地址不重复。每一项都返回可展示的
// 条目，前端据此把弹窗里的红色错误 / 黄色提示直接标出来，而不是等到创建
// 失败才报错。

import (
	"fmt"
	"strings"
)

// 预检条目级别。
const (
	checkError   = `error`
	checkWarning = `warning`
	checkInfo    = `info`
)

// CheckItem 一条预检结果。
type CheckItem struct {
	Key     string `json:"key"`
	Level   string `json:"level"`
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
}

// HostCapacity 宿主机可分配资源，随预检结果一起返回供前端展示。
type HostCapacity struct {
	CPUs           int    `json:"cpus"`
	MemTotalMB     int    `json:"mem_total_mb"`
	MemAvailMB     int    `json:"mem_avail_mb"`
	SwapAvailMB    int    `json:"swap_avail_mb"`
	DiskFreeMB     int    `json:"disk_free_mb"`
	DiskDir        string `json:"disk_dir,omitempty"`
	DefaultDiskDir string `json:"default_disk_dir,omitempty"`
	Bridge         string `json:"bridge,omitempty"`
	// NoNewPrivs 当前 GoPanel 进程是否启用了 NoNewPrivileges。
	// 为 true 时 LXC 启动会在 AppArmor 切换阶段被内核拒绝。
	NoNewPrivs bool `json:"no_new_privs"`
}

// PreflightResult 预检结果。
type PreflightResult struct {
	OK    bool          `json:"ok"`
	Items []CheckItem   `json:"items"`
	Host  HostCapacity  `json:"host"`
	Plan  PreflightPlan `json:"plan"`
}

// PreflightPlan 预检通过后的实际创建参数（含补全的桥与默认值）。
type PreflightPlan struct {
	Hostname string `json:"hostname"`
	Cores    int    `json:"cores"`
	MemoryMB int    `json:"memory_mb"`
	SwapMB   int    `json:"swap_mb"`
	// LinkType veth / macvlan；不使用网络时为空。
	LinkType string `json:"link_type,omitempty"`
	Bridge   string `json:"bridge,omitempty"`
	IP       string `json:"ip,omitempty"`
	ImageID  string `json:"image_id"`
	Source   string `json:"source"`
	DiskDir  string `json:"disk_dir,omitempty"`
}

// PreflightContainer 对创建参数做完整预检。
func PreflightContainer(opt CreateContainerOptions) PreflightResult {
	o := opt.normalized()
	res := PreflightResult{Items: []CheckItem{}}
	host := hostCapacity(o.DiskDir)
	res.Host = host
	add := func(level, key, msg, detail string) {
		res.Items = append(res.Items, CheckItem{Key: key, Level: level, Message: msg, Detail: detail})
	}
	if host.NoNewPrivs {
		add(checkError, `no_new_privs`, `GoPanel 进程启用了 NoNewPrivileges`,
			`LXC 启动会在 AppArmor 切换阶段失败；请为 gopanel.service 设置 NoNewPrivileges=no 后重启服务`)
	}

	if err := o.validate(); err != nil {
		add(checkError, `params`, `创建参数不合法`, err.Error())
		res.OK = false
		return res
	}

	exists, err := containerExists(o.Name)
	switch {
	case err != nil:
		add(checkError, `name`, `无法读取容器列表`, err.Error())
	case exists:
		add(checkError, `name`, `容器名已被占用`, `宿主机已存在同名容器 `+o.Name+`，请换一个名称`)
	}

	image, err := FindImage(o.ImageID)
	if err != nil {
		add(checkError, `image`, `镜像不可用`, err.Error())
	} else {
		res.Plan.ImageID = image.ID
		res.Plan.Source = image.Source
		if strings.Compare(image.Source, `local`) != 0 && !rootfsExists(image.Dist, image.Release, image.Arch, image.Variant) {
			add(checkWarning, `image`, `镜像尚未完整缓存`, `创建时将直接从镜像站下载，耗时取决于网络`)
		}
		needMB := int(image.Size/1024/1024*3 + 256)
		// 系统磁盘按 loop 镜像预留：稀疏文件按实际写入占用，预留额取镜像
		// 解包需求与 rootfs 容量的较大者，避免创建后立刻写满。
		if o.RootfsSizeGB*1024 > needMB {
			needMB = o.RootfsSizeGB * 1024
		}
		if host.DiskFreeMB > 0 && host.DiskFreeMB < needMB {
			add(checkError, `disk`, `磁盘空间不足`, fmt.Sprintf(`存储目录 %s 预计需要 %d MB（含 %d GiB 系统磁盘），当前可用 %d MB`, o.DiskDir, needMB, o.RootfsSizeGB, host.DiskFreeMB))
		} else {
			add(checkInfo, `disk`, `磁盘空间充足`, fmt.Sprintf(`存储目录 %s · 系统磁盘 %d GiB · 预计需要 %d MB · 可用 %d MB`, o.DiskDir, o.RootfsSizeGB, needMB, host.DiskFreeMB))
		}
	}

	linkType := o.networkLinkType()
	bridge := o.Network.Bridge
	if strings.Compare(o.Network.Mode, NetModeNone) != 0 {
		if strings.Compare(linkType, LinkTypeMacvlan) == 0 {
			if !bridgeExists(bridge) {
				add(checkError, `bridge`, `物理网卡不存在`, `宿主机没有名为 `+bridge+` 的接口`)
			} else if isLinuxBridge(bridge) {
				add(checkWarning, `macvlan_link`, `macvlan 上行是 Linux 桥`,
					`建议选择物理网卡；当前 `+bridge+` 是桥接口`)
			}
			add(checkWarning, `macvlan_host`, `macvlan 容器无法直接访问宿主机 IP`,
				`容器可访问局域网和外部网络，但与宿主机本机地址隔离；需要访问宿主机服务时请改用桥接口`)
		} else {
			if strings.Compare(bridge, ``) == 0 {
				bridge = defaultBridge()
				if strings.Compare(bridge, ``) == 0 {
					bridge = DefaultLXCBridge
					add(checkWarning, `bridge`, `未发现现有桥接口`, `创建时将自动创建 `+DefaultLXCBridge+` 并配置 DHCP / NAT`)
				}
			} else if !bridgeExists(bridge) {
				add(checkError, `bridge`, `桥接口不存在`, `宿主机没有名为 `+bridge+` 的接口`)
			}
			status := InspectLXCNetwork(NetworkCreateOptions{Bridge: bridge})
			if !status.Ready {
				add(checkWarning, `network_ready`, `宿主机网络尚未就绪`,
					strings.Join(status.Issues, `；`)+`；创建容器时将自动修复`)
			}
		}
	} else {
		bridge = ``
		linkType = ``
	}
	res.Plan.LinkType = linkType
	res.Plan.Bridge = bridge

	if o.MemoryMB >= host.MemTotalMB {
		add(checkError, `memory`, `内存超过宿主机总量`, fmt.Sprintf(`申请 %d MB，宿主机共 %d MB`, o.MemoryMB, host.MemTotalMB))
	} else if host.MemAvailMB > 0 && o.MemoryMB > host.MemAvailMB {
		add(checkWarning, `memory`, `内存申请接近上限`, fmt.Sprintf(`当前可用 %d MB，申请 %d MB，可能触发宿主内存回收`, host.MemAvailMB, o.MemoryMB))
	}
	if o.SwapMB > 0 && host.SwapAvailMB > 0 && o.SwapMB > host.SwapAvailMB {
		add(checkWarning, `swap`, `swap 申请超过宿主机可用`, fmt.Sprintf(`当前可用 %d MB，申请 %d MB`, host.SwapAvailMB, o.SwapMB))
	}
	if o.Cores > host.CPUs {
		add(checkError, `cpu`, `CPU 核数超过宿主机`, fmt.Sprintf(`申请 %d 核，宿主机 %d 核`, o.Cores, host.CPUs))
	}

	if strings.Compare(o.Network.Mode, NetModeStatic) == 0 {
		if used := staticIPInUse(o.Network.IP); strings.Compare(used, ``) != 0 {
			add(checkError, `ip`, `静态 IP 已被占用`, `容器 `+used+` 已使用 `+o.Network.IP)
		}
		res.Plan.IP = o.Network.IP
	}

	if strings.Compare(o.Network.Mode, NetModeNone) == 0 {
		add(checkWarning, `network`, `未配置网络`, `容器创建后无法联网，需要事后手动配置网卡`)
	}
	if len(o.Binds) > 0 {
		add(checkInfo, `binds`, `目录绑定挂载`, fmt.Sprintf(`共 %d 条宿主机目录将绑定进容器，面板不会复制或删除源目录`, len(o.Binds)))
	}
	add(checkInfo, `plan`, `创建计划`, fmt.Sprintf(`%s · 主机名 %s · %d 核 / %d MB 内存 / %d MB swap · %s`,
		o.ImageID, o.Hostname, o.Cores, o.MemoryMB, o.SwapMB, networkPlanSummary(linkType, bridge)))

	res.Plan.Hostname = o.Hostname
	res.Plan.DiskDir = o.DiskDir
	res.Plan.Cores = o.Cores
	res.Plan.MemoryMB = o.MemoryMB
	res.Plan.SwapMB = o.SwapMB
	res.OK = true
	for _, item := range res.Items {
		if strings.Compare(item.Level, checkError) == 0 {
			res.OK = false
		}
	}
	return res
}

func networkPlanSummary(linkType, bridge string) string {
	if strings.Compare(bridge, ``) == 0 {
		return `无网络`
	}
	if strings.Compare(linkType, LinkTypeMacvlan) == 0 {
		return `macvlan 直连 ` + bridge
	}
	return `桥 ` + bridge
}
