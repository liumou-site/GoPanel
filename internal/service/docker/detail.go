// detail.go 容器 / 镜像详情读取（列表页点击名称后展开的详情视图）。
//
// 与列表接口的取数口径不同：这里按需 inspect 单个对象，返回运行态配置、
// 挂载、网络、端口等明细，字段取自 Docker Engine API，不做二次加工。
package docker

import (
	"context"
	"strings"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"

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
