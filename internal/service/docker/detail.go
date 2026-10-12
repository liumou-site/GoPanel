// detail.go 容器 / 镜像详情读取（列表页点击名称后展开的详情视图）。
//
// 与列表接口的取数口径不同：这里按需 inspect 单个对象，返回运行态配置、
// 挂载、网络、端口等明细，字段取自 Docker Engine API，不做二次加工。
package docker

import (
	"context"
	"strings"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"

	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// ContainerMount 容器挂载项（命名卷 / 绑定挂载 / tmpfs 统一视图）。
type ContainerMount struct {
	Type        string `json:"type"`        // 挂载类型（bind/volume/tmpfs）
	Name        string `json:"name"`        // 卷名（命名卷时有值）
	Source      string `json:"source"`      // 宿主侧来源（绑定路径或卷在宿主上的位置）
	Destination string `json:"destination"` // 容器内目标路径
	Mode        string `json:"mode"`        // 挂载选项（如 ro,z）
	RW          bool   `json:"rw"`          // 是否可写
}

// ContainerPortMapping 容器端口映射项。
type ContainerPortMapping struct {
	IP          string `json:"ip"`           // 宿主绑定地址（未指定时为空）
	PrivatePort uint16 `json:"private_port"` // 容器端口
	PublicPort  uint16 `json:"public_port"`  // 宿主端口（未发布时为 0）
	Type        string `json:"type"`         // 协议（tcp/udp/sctp）
}

// ContainerNetworkEndpoint 容器加入的网络端点。
type ContainerNetworkEndpoint struct {
	Name        string   `json:"name"`          // 网络名
	NetworkID   string   `json:"network_id"`    // 网络 ID
	IPAddress   string   `json:"ip_address"`    // 容器在该网络的 IPv4 地址
	Gateway     string   `json:"gateway"`       // 网关地址
	MacAddress  string   `json:"mac_address"`   // MAC 地址
	IPPrefixLen int      `json:"ip_prefix_len"` // IPv4 掩码长度
	Aliases     []string `json:"aliases"`       // 网络别名
}

// ContainerDetail 容器详情视图。
type ContainerDetail struct {
	ID           string `json:"id"`            // 容器 ID
	Name         string `json:"name"`          // 容器名（去掉前导 /）
	Image        string `json:"image"`         // 使用的镜像
	ImageID      string `json:"image_id"`      // 镜像 ID
	State        string `json:"state"`         // 容器状态（running/exited 等）
	Running      bool   `json:"running"`       // 是否运行中
	RestartCount int    `json:"restart_count"` // 重启次数
	ExitCode     int    `json:"exit_code"`     // 退出码
	Created      string `json:"created"`       // 创建时间（RFC3339）
	StartedAt    string `json:"started_at"`    // 启动时间（RFC3339，未启动为空）
	FinishedAt   string `json:"finished_at"`   // 结束时间（RFC3339，运行中为空）

	Platform      string   `json:"platform"`       // 平台（如 linux/amd64）
	Hostname      string   `json:"hostname"`       // 容器主机名
	WorkingDir    string   `json:"working_dir"`    // 工作目录
	User          string   `json:"user"`           // 运行用户
	Privileged    bool     `json:"privileged"`     // 是否特权模式
	RestartPolicy string   `json:"restart_policy"` // 重启策略
	NetworkMode   string   `json:"network_mode"`   // 网络模式
	Entrypoint    string   `json:"entrypoint"`     // 入口点（空格拼接）
	Cmd           string   `json:"cmd"`            // 启动命令（空格拼接）
	Env           []string `json:"env"`            // 环境变量（KEY=VALUE）
	Labels        []string `json:"labels"`         // 标签（KEY=VALUE）

	Ports    []ContainerPortMapping     `json:"ports"`    // 端口映射
	Mounts   []ContainerMount           `json:"mounts"`   // 挂载
	Networks []ContainerNetworkEndpoint `json:"networks"` // 加入的网络
}

// ContainerDetail 读取单个容器详情（ref 可为 ID 或名称）。
func (s *Service) ContainerDetail(ref string) (*ContainerDetail, error) {
	ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return nil, err
	}
	res, err := cli.ContainerInspect(ctx, ref, client.ContainerInspectOptions{})
	if err != nil {
		logger.Error(`查询容器详情失败`, zap.String(`ref`, ref), zap.Error(err))
		return nil, err
	}
	return buildContainerDetail(&res.Container), nil
}

// ImageDetail 镜像详情视图。
type ImageDetail struct {
	ID           string   `json:"id"`            // 镜像 ID
	Tags         []string `json:"tags"`          // 标签列表（RepoTags）
	Digests      []string `json:"digests"`       // 摘要列表（RepoDigests）
	SizeBytes    int64    `json:"size_bytes"`    // 镜像总大小（含各层，字节）
	Created      string   `json:"created"`       // 构建时间（RFC3339）
	Architecture string   `json:"architecture"`  // 架构
	Variant      string   `json:"variant"`       // 架构变体（如 v8）
	OS           string   `json:"os"`            // 操作系统
	OSVersion    string   `json:"os_version"`    // 系统版本（Windows 有值）
	Author       string   `json:"author"`        // 作者
	Comment      string   `json:"comment"`       // 镜像注释
	LastTagTime  string   `json:"last_tag_time"` // 最近打标签时间（RFC3339）
	Entrypoint   string   `json:"entrypoint"`    // 入口点（空格拼接）
	Cmd          string   `json:"cmd"`           // 启动命令（空格拼接）
	WorkingDir   string   `json:"working_dir"`   // 工作目录
	User         string   `json:"user"`          // 默认运行用户
	Env          []string `json:"env"`           // 环境变量（KEY=VALUE）
	Labels       []string `json:"labels"`        // 标签（KEY=VALUE）
	ExposedPorts []string `json:"exposed_ports"` // 暴露端口（如 80/tcp）
	Volumes      []string `json:"volumes"`       // 声明的卷路径
}

// ImageDetail 读取单个镜像详情（ref 可为 ID 或 tag）。
func (s *Service) ImageDetail(ref string) (*ImageDetail, error) {
	ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return nil, err
	}
	res, err := cli.ImageInspect(ctx, ref)
	if err != nil {
		logger.Error(`查询镜像详情失败`, zap.String(`ref`, ref), zap.Error(err))
		return nil, err
	}
	return buildImageDetail(&res.InspectResponse), nil
}

// joinSlice 以空格拼接命令片段。
func joinSlice(parts []string) string {
	return strings.TrimSpace(strings.Join(parts, ` `))
}

// NetworkSubnet 网络 IPAM 子网配置。
type NetworkSubnet struct {
	Subnet  string `json:"subnet"`   // 子网（CIDR）
	IPRange string `json:"ip_range"` // 可分配地址范围（CIDR，未设置时为空）
	Gateway string `json:"gateway"`  // 网关地址（未设置时为空）
}

// NetworkContainer 网络上的容器端点（attach 明细）。
type NetworkContainer struct {
	Name        string `json:"name"`         // 容器名
	ID          string `json:"id"`           // 容器 ID（inspect 的 map 键）
	EndpointID  string `json:"endpoint_id"`  // 端点 ID
	IPv4Address string `json:"ipv4_address"` // IPv4 地址（CIDR，未分配时为空）
	IPv6Address string `json:"ipv6_address"` // IPv6 地址（CIDR，未分配时为空）
	MacAddress  string `json:"mac_address"`  // MAC 地址
}

// NetworkSubnetStatus 子网的地址分配运行时状态。
type NetworkSubnetStatus struct {
	Subnet              string `json:"subnet"`                // 子网（CIDR）
	IPsInUse            uint64 `json:"ips_in_use"`            // 已占用地址数
	DynamicIPsAvailable uint64 `json:"dynamic_ips_available"` // 剩余可动态分配地址数
}

// NetworkDetail 网络详情视图。
type NetworkDetail struct {
	ID         string `json:"id"`          // 网络 ID
	Name       string `json:"name"`        // 网络名
	Driver     string `json:"driver"`      // 网络驱动（bridge/overlay 等）
	Scope      string `json:"scope"`       // 作用域（local/swarm）
	Created    string `json:"created"`     // 创建时间（RFC3339）
	IPv4       bool   `json:"ipv4"`        // 是否启用 IPv4
	IPv6       bool   `json:"ipv6"`        // 是否启用 IPv6
	Internal   bool   `json:"internal"`    // 是否仅允许内部互联
	Attachable bool   `json:"attachable"`  // 是否允许手动 attach（swarm）
	Ingress    bool   `json:"ingress"`     // 是否为 swarm 路由网格入口网络
	ConfigOnly bool   `json:"config_only"` // 是否为「仅配置」网络
	ConfigFrom string `json:"config_from"` // 配置来源网络（仅配置网络有值）

	IPAMDriver  string                `json:"ipam_driver"`  // IPAM 驱动
	Subnets     []NetworkSubnet       `json:"subnets"`      // 子网配置
	IPAMOptions []string              `json:"ipam_options"` // IPAM 驱动选项（KEY=VALUE）
	Options     []string              `json:"options"`      // 网络驱动选项（KEY=VALUE）
	Labels      []string              `json:"labels"`       // 标签（KEY=VALUE）
	Containers  []NetworkContainer    `json:"containers"`   // 已连接的容器
	SubnetStats []NetworkSubnetStatus `json:"subnet_stats"` // 子网地址分配状态
}

// NetworkDetail 读取单个网络详情（ref 可为 ID 或名称）。
func (s *Service) NetworkDetail(ref string) (*NetworkDetail, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return nil, err
	}
	res, err := cli.NetworkInspect(ctx, ref, client.NetworkInspectOptions{})
	if err != nil {
		logger.Error(`查询网络详情失败`, zap.String(`ref`, ref), zap.Error(err))
		return nil, err
	}
	return buildNetworkDetail(&res.Network), nil
}

// VolumeUsage 卷用量（来自 system df：仅统计真实用量，不触发额外扫描）。
type VolumeUsage struct {
	RefCount int64 `json:"ref_count"` // 引用该卷的容器数（-1 表示不可用）
	Size     int64 `json:"size"`      // 占用空间（字节，-1 表示驱动不支持）
}

// VolumeDetail 卷详情视图。
type VolumeDetail struct {
	Name       string   `json:"name"`       // 卷名
	Driver     string   `json:"driver"`     // 卷驱动
	Scope      string   `json:"scope"`      // 作用域（local/global）
	Mountpoint string   `json:"mountpoint"` // 宿主机挂载点
	CreatedAt  string   `json:"created_at"` // 创建时间（RFC3339，未提供时为空）
	Labels     []string `json:"labels"`     // 标签（KEY=VALUE）
	Options    []string `json:"options"`    // 驱动选项（KEY=VALUE）
	Status     []string `json:"status"`     // 驱动回报的底层状态（KEY=VALUE）

	RefCount int64 `json:"ref_count"` // 引用容器数（未统计时为 -1）
	Size     int64 `json:"size"`      // 占用空间（字节，未统计时为 -1）
}

// VolumeDetail 读取单个卷详情（ref 为卷名）。
//
// 用量（引用数 / 占用空间）在 inspect 结果里**没有**，只能从 `system df` 取；
// 该接口成本较高，因此**失败不阻断详情**：用量失败只让两个数值停在 -1，
// 卷的标识与配置照常返回（列表页点开不能因为一条统计就把整个抽屉打空）。
func (s *Service) VolumeDetail(ref string) (*VolumeDetail, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return nil, err
	}
	res, err := cli.VolumeInspect(ctx, ref, client.VolumeInspectOptions{})
	if err != nil {
		logger.Error(`查询卷详情失败`, zap.String(`ref`, ref), zap.Error(err))
		return nil, err
	}
	detail := buildVolumeDetail(&res.Volume)
	if usage, err := cli.DiskUsage(ctx, client.DiskUsageOptions{Volumes: true, Verbose: true}); err != nil {
		logger.Warn(`查询卷用量失败（详情照常返回）`, zap.String(`ref`, ref), zap.Error(err))
	} else {
		applyVolumeUsage(detail, usage.Volumes.Items)
	}
	return detail, nil
}
