// export_model.go 导出文件的数据结构（compose 子集）。
//
// 只保留「可由 docker run 参数等价重建」的字段：容器运行态信息（IP、状态、
// 创建时间等）不参与导出，保证生成的 compose 文件可被 `docker compose up -d` 直接使用。
package container

import "gopkg.in/yaml.v3"

// ComposeFile 导出的 compose 文件根结构（version 字段已在新版 compose 规范中废弃，不再输出）。
type ComposeFile struct {
	Name     string                 `yaml:"name,omitempty"`     // 项目名
	Services map[string]*ComposeSvc `yaml:"services"`           // 服务名 -> 服务定义
	Networks map[string]*ComposeNet `yaml:"networks,omitempty"` // 网络名 -> 网络定义
	Volumes  map[string]*ComposeVol `yaml:"volumes,omitempty"`  // 卷名 -> 卷定义
}

// ComposeSvc 单个服务定义。
type ComposeSvc struct {
	Image         string              `yaml:"image,omitempty"`             // 镜像
	ContainerName string              `yaml:"container_name,omitempty"`    // 固定容器名
	Hostname      string              `yaml:"hostname,omitempty"`          // 容器主机名
	Domainname    string              `yaml:"domainname,omitempty"`        // 容器域名
	User          string              `yaml:"user,omitempty"`              // 运行用户
	Restart       string              `yaml:"restart,omitempty"`           // 重启策略
	WorkingDir    string              `yaml:"working_dir,omitempty"`       // 工作目录
	Privileged    bool                `yaml:"privileged,omitempty"`        // 是否特权模式
	StdinOpen     bool                `yaml:"stdin_open,omitempty"`        // 是否保持 stdin 开启
	Tty           bool                `yaml:"tty,omitempty"`               // 是否分配 TTY
	ReadOnly      bool                `yaml:"read_only,omitempty"`         // 是否只读根文件系统
	Init          *bool               `yaml:"init,omitempty"`              // 是否以 init 为 1 号进程
	Entrypoint    []string            `yaml:"entrypoint,omitempty"`        // 入口点
	Command       []string            `yaml:"command,omitempty"`           // 启动命令
	Environment   []string            `yaml:"environment,omitempty"`       // 环境变量列表
	Ports         []string            `yaml:"ports,omitempty"`             // 端口映射
	Expose        []string            `yaml:"expose,omitempty"`            // 暴露端口（不映射到宿主）
	Volumes       []string            `yaml:"volumes,omitempty"`           // 挂载卷
	Tmpfs         []string            `yaml:"tmpfs,omitempty"`             // tmpfs 挂载
	Networks      []string            `yaml:"networks,omitempty"`          // 加入的网络
	NetworkMode   string              `yaml:"network_mode,omitempty"`      // 网络模式（如 host）
	Aliases       map[string][]string `yaml:"-"`                           // 网络别名（不导出到 YAML）
	ExtraHosts    []string            `yaml:"extra_hosts,omitempty"`       // 额外 hosts 映射
	DNS           []string            `yaml:"dns,omitempty"`               // 自定义 DNS
	DNSSearch     []string            `yaml:"dns_search,omitempty"`        // DNS 搜索域
	CapAdd        []string            `yaml:"cap_add,omitempty"`           // 添加的 Linux 能力
	CapDrop       []string            `yaml:"cap_drop,omitempty"`          // 丢弃的 Linux 能力
	Devices       []string            `yaml:"devices,omitempty"`           // 设备映射
	SecurityOpt   []string            `yaml:"security_opt,omitempty"`      // 安全选项
	Sysctls       map[string]string   `yaml:"sysctls,omitempty"`           // 内核参数
	Ulimits       map[string]string   `yaml:"ulimits,omitempty"`           // ulimit 限制
	Labels        map[string]string   `yaml:"labels,omitempty"`            // 标签
	Pid           string              `yaml:"pid,omitempty"`               // PID 命名空间
	Ipc           string              `yaml:"ipc,omitempty"`               // IPC 命名空间
	CgroupParent  string              `yaml:"cgroup_parent,omitempty"`     // 父 cgroup
	ShmSize       string              `yaml:"shm_size,omitempty"`          // /dev/shm 大小
	StopSignal    string              `yaml:"stop_signal,omitempty"`       // 停止信号
	StopGrace     string              `yaml:"stop_grace_period,omitempty"` // 停止宽限期
	Logging       *ComposeLogging     `yaml:"logging,omitempty"`           // 日志驱动配置
	Healthcheck   *ComposeHealth      `yaml:"healthcheck,omitempty"`       // 健康检查
	Deploy        *ComposeDeploy      `yaml:"deploy,omitempty"`            // 部署资源限制
	CPUShares     int64               `yaml:"cpu_shares,omitempty"`        // CPU 权重
	CPUPeriod     int64               `yaml:"cpu_period,omitempty"`        // CPU 周期（微秒）
	CPUQuota      int64               `yaml:"cpu_quota,omitempty"`         // CPU 配额（微秒）
	CPUSet        string              `yaml:"cpuset,omitempty"`            // 允许的 CPU 核
	MemLimit      string              `yaml:"mem_limit,omitempty"`         // 内存上限
	MemReserve    string              `yaml:"mem_reservation,omitempty"`   // 内存预留
	MemSwapLimit  string              `yaml:"mem_swap_limit,omitempty"`    // 内存+交换上限
}

// ComposeNet 自定义网络定义（导出时仅保留外部化声明之外的最小信息）。
type ComposeNet struct {
	External bool   `yaml:"external,omitempty"` // 是否为外部已存在网络
	Name     string `yaml:"name,omitempty"`     // 网络名
	Driver   string `yaml:"driver,omitempty"`   // 网络驱动（bridge/overlay）
}

// ComposeVol 命名卷定义。
type ComposeVol struct {
	External bool   `yaml:"external,omitempty"` // 是否为外部已存在卷
	Name     string `yaml:"name,omitempty"`     // 卷名
	Driver   string `yaml:"driver,omitempty"`   // 卷驱动
}

// ComposeLogging 日志驱动配置。
type ComposeLogging struct {
	Driver  string            `yaml:"driver,omitempty"`  // 日志驱动名
	Options map[string]string `yaml:"options,omitempty"` // 驱动选项
}

// ComposeHealth 健康检查配置。
type ComposeHealth struct {
	Test        []string `yaml:"test,omitempty"`         // 检查命令
	Interval    string   `yaml:"interval,omitempty"`     // 检查间隔
	Timeout     string   `yaml:"timeout,omitempty"`      // 单次超时
	Retries     int      `yaml:"retries,omitempty"`      // 失败重试次数
	StartPeriod string   `yaml:"start_period,omitempty"` // 启动宽限期
}

// ComposeDeploy 资源限制（新版 compose 用 deploy.resources.limits 表达）。
type ComposeDeploy struct {
	Resources *ComposeResources `yaml:"resources,omitempty"` // 资源限制
}

// ComposeResources 资源限制明细。
type ComposeResources struct {
	Limits       *ComposeResourceLimits `yaml:"limits,omitempty"`       // 上限
	Reservations *ComposeResourceLimits `yaml:"reservations,omitempty"` // 预留
}

// ComposeResourceLimits CPU / 内存限制。
type ComposeResourceLimits struct {
	CPUs   string `yaml:"cpus,omitempty"`   // CPU 核数（如 "0.5"）
	Memory string `yaml:"memory,omitempty"` // 内存大小（如 "512M"）
}

// Marshal 序列化 compose 文件为 YAML（2 空格缩进，UTF-8）。
func (f *ComposeFile) Marshal() ([]byte, error) {
	out, err := yaml.Marshal(f)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ExportResult 单容器导出结果。
type ExportResult struct {
	// FileName 建议文件名（<容器名>-compose.yml）
	FileName string
	// Content 生成的 compose YAML（或原始编排文件原文）
	Content []byte
	// Warnings 无法完全还原或需要人工确认的点（如命名卷、设备映射）
	Warnings []string
	// Source 内容来源：原始编排文件 / 逐容器反推
	Source ExportSource
}
