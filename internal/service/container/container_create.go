// container_create.go 创建容器（参考 1Panel 的「创建容器」表单能力）。
//
// 流程：入参纯校验（名称/镜像/端口/挂载/重启策略）→ 任务化执行：
// 镜像检查（缺失或 force_pull 时拉取，复用编排的逐层进度渲染）→
// 组装 Config/HostConfig/NetworkingConfig 创建容器（cmd / entrypoint
// 未填时回落镜像默认值）→ 启动；启动失败删除半成品容器后报错。
// 配置组装为纯函数不触 Docker，由单测覆盖映射关系。
package container

import (
	"context"
	"fmt"
	"net/netip"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"

	"github.com/moby/moby/client"
)

// containerNameMaxLen 容器名长度上限（Docker 自身约束为 255，面板收紧防误粘）
const containerNameMaxLen = 128

// containerRestartPolicies 支持的重启策略（no = 不设置）
var containerRestartPolicies = map[string]bool{`no`: true, `always`: true, `on-failure`: true, `unless-stopped`: true}

// ContainerCreatePort 端口映射（host_port 为空表示随机分配）
type ContainerCreatePort struct {
	HostIP        string `json:"host_ip"`        // 绑定的宿主 IP（可空=全部网卡）
	HostPort      string `json:"host_port"`      // 宿主端口（可空=随机）
	ContainerPort string `json:"container_port"` // 容器端口（必填，数字）
	Protocol      string `json:"protocol"`       // tcp / udp（默认 tcp）
}

// ContainerCreateMount 存储挂载（host_path 支持宿主目录或命名卷）
type ContainerCreateMount struct {
	HostPath      string `json:"host_path"`      // 宿主路径 / 命名卷（必填）
	ContainerPath string `json:"container_path"` // 容器内路径（必填）
	Mode          string `json:"mode"`           // ro / rw / 空
}

// ContainerCreateKV 键值对（环境变量 / 标签 / extra hosts）
type ContainerCreateKV struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// ContainerCreateInput 创建容器入参（对齐 1Panel 创建表单的主干能力）。
type ContainerCreateInput struct {
	Name       string `json:"name"`               // 容器名（必填，唯一）
	Endpoint   string `json:"endpoint,omitempty"` // 目标引擎端点（留空 = 当前默认引擎）
	Image      string `json:"image"`              // 镜像（必填）
	ForcePull  bool   `json:"force_pull"`         // 创建前强制拉取最新镜像
	AutoRemove bool   `json:"auto_remove"`
	PublishAll bool   `json:"publish_all"` // 暴露全部镜像声明端口（随机宿主端口）

	Ports  []ContainerCreatePort  `json:"ports"`  // 端口映射（publish_all 时忽略）
	Mounts []ContainerCreateMount `json:"mounts"` // 存储挂载
	Env    []ContainerCreateKV    `json:"env"`    // 环境变量
	Labels []ContainerCreateKV    `json:"labels"` // 标签

	Network    string              `json:"network"`     // 加入的网络（空 = Docker 默认 bridge）
	Aliases    []string            `json:"aliases"`     // 网络内别名
	StaticIP   string              `json:"static_ip"`   // 固定 IPv4（仅在指定自定义网络时生效）
	Hostname   string              `json:"hostname"`    // 容器主机名
	ExtraHosts []ContainerCreateKV `json:"extra_hosts"` // 额外 hosts（host → ip）

	Cmd        []string `json:"cmd"`        // 容器命令（空回落镜像默认）
	Entrypoint []string `json:"entrypoint"` // 入口（空回落镜像默认）
	WorkingDir string   `json:"working_dir"`
	User       string   `json:"user"`
	TTY        bool     `json:"tty"`
	OpenStdin  bool     `json:"open_stdin"`

	Privileged bool    `json:"privileged"`
	CPUShares  int64   `json:"cpu_shares"` // 相对权重（默认 1024，0 = 默认）
	NanoCPUs   float64 `json:"nano_cpus"`  // CPU 核数上限（0 = 不限）
	MemoryMB   float64 `json:"memory_mb"`  // 内存上限 MB（0 = 不限）
	Restart    string  `json:"restart"`    // no / always / on-failure / unless-stopped
}

// CreateContainer 创建容器：校验通过后创建后台任务（镜像检查/拉取 → 创建 →
// 启动），返回任务 ID 供弹窗与任务中心轮询。同名容器的并发创建由任务防重入
// （ResourceUuid=容器名）约束。
func (s *Service) CreateContainer(in *ContainerCreateInput) (string, error) {
	if err := validateContainerCreateInput(in); err != nil {
		return ``, err
	}
	target, err := resolveEngineTarget(in.Endpoint)
	if err != nil {
		return ``, err
	}
	cli, err := target.client()
	if err != nil {
		return ``, err
	}
	defer func() { _ = cli.Close() }()
	// 重名校验：docker 创建重名容器报错信息不直观，这里提前拦截
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	if _, err := cli.ContainerInspect(ctx, in.Name, client.ContainerInspectOptions{}); err == nil {
		return ``, berrors.New(berrors.CodeDockerContainerNameConflict,
			fmt.Sprintf(`容器 %s 已存在，请换一个名称或先删除同名容器`, in.Name))
	}
	// 自定义网络 + 固定 IP：静态地址依赖网络 inspect 校验（存在性 / 驱动 / 子网 /
	// 占用），放在任务外先拦一道，避免任务跑完才报「创建容器失败」
	netName, staticIP, err := s.resolveContainerNetwork(cli, in.Network, in.StaticIP)
	if err != nil {
		return ``, err
	}
	tc := &containerCreateContext{
		input: in, target: target, staticIP: staticIP, network: netName,
		warnings: rootlessCreateWarnings(target, in),
	}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeDocker,
		Operate:      taskdata.OperateContainerCreate,
		Name:         fmt.Sprintf(`创建容器 [%s] · %s`, in.Name, target.Label()),
		ResourceUuid: in.Name,
	},
		tasksvc.Step{Name: `检查镜像`, Fn: taskStepCreateCheckImage(tc)},
		tasksvc.Step{Name: `创建容器`, Fn: taskStepCreateContainer(tc)},
		tasksvc.Step{Name: `启动容器`, Fn: taskStepStartCreatedContainer(tc)},
	)
}

// containerCreateContext 创建容器任务的共享上下文。
type containerCreateContext struct {
	input       *ContainerCreateInput
	target      EngineTarget // 创建时固定的目标引擎
	containerID string       // 创建成功后的容器 ID（启动失败时清理用）
	network     string       // 校验后的自定义网络名（空 = 默认 bridge）
	staticIP    netip.Addr   // 校验后的固定 IPv4（零值 = 不指定）
	warnings    []string     // rootless Podman 等目标引擎的预检提示
}

// client 返回任务固定目标的客户端，避免执行期间切换默认引擎导致串台。
func (tc *containerCreateContext) client() (*client.Client, error) {
	return tc.target.client()
}

// taskStepCreateCheckImage 镜像检查：本地缺失或 force_pull 时拉取（本地已有
// 但拉取失败时按编排口径降级使用本地镜像）。
func taskStepCreateCheckImage(tc *containerCreateContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		r.Logf(`目标引擎：%s（%s）`, tc.target.Label(), tc.target.Endpoint)
		for _, warning := range tc.warnings {
			r.Logf(`⚠ %s`, warning)
		}
		cli, err := tc.client()
		if err != nil {
			return err
		}
		defer func() { _ = cli.Close() }()
		exists, err := imageExists(ctx, cli, tc.input.Image)
		if err != nil {
			return fmt.Errorf(`检查镜像失败: %v`, err)
		}
		if exists && !tc.input.ForcePull {
			r.Logf(`镜像 %s 本地已存在，跳过拉取`, tc.input.Image)
			return nil
		}
		if !exists {
			r.Logf(`镜像 %s 本地不存在，开始拉取`, tc.input.Image)
		}
		if err := Svc.pullViaMirror(ctx, cli, tc.input.Image, r); err != nil {
			exists, existErr := imageExists(ctx, cli, tc.input.Image)
			if existErr == nil && exists {
				r.Logf(`⚠ 拉取失败（%v），使用本地已有镜像继续`, err)
				return nil
			}
			// 本地没有、仓库也拉不到：这是**前置条件不满足**，不是「创建失败」——
			// 给业务错误码，用户知道该去核对镜像名或检查网络 / 镜像加速。
			return berrors.Wrap(berrors.CodeDockerImageNotFound,
				fmt.Sprintf(`镜像 %s 本地不存在且拉取失败，请检查镜像名是否正确、网络与镜像加速是否可用`, tc.input.Image), err)
		}
		return nil
	}
}

// taskStepCreateContainer 组装配置并创建容器（未启动）；创建失败或后续启动
// 失败时清理半成品。
func taskStepCreateContainer(tc *containerCreateContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		cli, err := tc.client()
		if err != nil {
			return err
		}
		defer func() { _ = cli.Close() }()
		config, hostConf, netConf, err := buildContainerSpec(tc.input, tc.network, tc.staticIP)
		if err != nil {
			return err
		}
		// cmd / entrypoint 未填时回落镜像默认值（镜像层配置仅在本地镜像存在时可得）
		if len(config.Cmd) == 0 || len(config.Entrypoint) == 0 {
			if img, err := cli.ImageInspect(ctx, tc.input.Image); err == nil && img.Config != nil {
				if len(config.Cmd) == 0 {
					config.Cmd = img.Config.Cmd
				}
				if len(config.Entrypoint) == 0 {
					config.Entrypoint = img.Config.Entrypoint
				}
			}
		}
		r.Command(`POST /containers/create?name=` + tc.input.Name + `（Docker Engine API 创建容器）`)
		res, err := cli.ContainerCreate(ctx, client.ContainerCreateOptions{
			Config: config, HostConfig: hostConf, NetworkingConfig: netConf, Name: tc.input.Name,
		})
		if err != nil {
			return fmt.Errorf(`创建容器失败: %v`, err)
		}
		tc.containerID = res.ID
		for _, w := range res.Warnings {
			r.Logf(`⚠ %s`, w)
		}
		if tc.staticIP.IsValid() {
			r.Logf(`已加入网络 %s，固定 IP %s`, tc.network, tc.staticIP)
		}
		r.Logf(`容器已创建：%s`, shortID(res.ID))
		return nil
	}
}

// taskStepStartCreatedContainer 启动刚创建的容器；失败时删除半成品容器。
func taskStepStartCreatedContainer(tc *containerCreateContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		cli, err := tc.client()
		if err != nil {
			return err
		}
		defer func() { _ = cli.Close() }()
		r.Command(`POST /containers/` + shortID(tc.containerID) + `/start（启动容器）`)
		if _, err := cli.ContainerStart(ctx, tc.containerID, client.ContainerStartOptions{}); err != nil {
			r.Command(`DELETE /containers/` + shortID(tc.containerID) + `?force=1（启动失败，清理半成品）`)
			if _, rmErr := cli.ContainerRemove(ctx, tc.containerID, client.ContainerRemoveOptions{Force: true}); rmErr != nil {
				r.Logf(`⚠ 清理半成品容器失败: %v`, rmErr)
			}
			return fmt.Errorf(`启动容器失败（半成品已清理）: %v`, err)
		}
		r.SetResult(`容器 [%s] 创建并启动完成`, tc.input.Name)
		Svc.InvalidateInfo()
		return nil
	}
}
