// runtime.go 容器运行时状态与 Docker 专属能力门禁辅助。
package container

import (
	"strings"

	"github.com/gin-gonic/gin"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
	"cnb.cool/liuyi178/library/response"
)

// runtimeState 容器页顶部展示的引擎状态。
type runtimeState struct {
	Endpoint string `json:"endpoint"`
	Kind     string `json:"kind"`
	// Owner 端点所属宿主用户（rootless Podman / 用户态 Kiri）。
	Owner      string `json:"owner,omitempty"`
	Reachable  bool   `json:"reachable"`
	Version    string `json:"version,omitempty"`
	APIVersion string `json:"api_version,omitempty"`
	Message    string `json:"message,omitempty"`
	// DockerOnlyCapabilities 是否允许 daemon.json 配置 / 守护进程重启 / 系统镜像源写入。
	DockerOnlyCapabilities bool `json:"docker_only_capabilities"`
	// ImageManagement / NetworkManagement / VolumeManagement / ComposeManagement
	// 当前引擎是否具备 Docker 等价语义。LXC 仅支持容器生命周期，对应页面在
	// 前端隐藏，服务端也不会伪造镜像/网络/卷数据。
	ImageManagement   bool `json:"image_management"`
	NetworkManagement bool `json:"network_management"`
	// NetworkWrite 当前引擎是否支持创建 / 删除 / 接入网络。LXC 的网络就是
	// 宿主机桥接口，面板只做只读展示，写操作交给宿主机网络设置。
	NetworkWrite      bool `json:"network_write"`
	VolumeManagement  bool `json:"volume_management"`
	ComposeManagement bool `json:"compose_management"`
	// ContainerCreate 是否支持按 Docker 镜像语义创建容器（选择 Docker 镜像后
	// image pull → create → start）。LXC 为 false，改用 LXCContainerCreate。
	ContainerCreate bool `json:"container_create"`
	// LXCContainerCreate 是否支持 LXC 专用创建流程（选择 LXC 模板/本地镜像 →
	// 预检 → lxc-create → 启动确认）。仅 LXC 引擎为 true，容器页据此给出
	// 与 Docker 不同的创建入口。
	LXCContainerCreate bool `json:"lxc_container_create"`
	// ContainerExport 是否支持容器导出 YAML / 文件归档。LXC 没有对应接口。
	ContainerExport bool `json:"container_export"`
	// ContainerClean 是否支持按 Docker 语义清理非运行容器。LXC 没有 prune 接口。
	ContainerClean bool `json:"container_clean"`
	// BuilderManagement 是否支持 Docker Buildx 构建器管理（仅 Docker 引擎）。
	BuilderManagement bool `json:"builder_management"`
}

// Runtime 查询当前引擎与连通状态（显式调用，读路径不额外探测）。
//
// @Summary 容器引擎运行状态
// @Description 返回当前生效的引擎端点、类型、版本、连通状态与 Docker 专属能力开关
// @Tags container
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/runtime [get]
func (h *Handler) Runtime(c *gin.Context) {
	// 当前引擎决定安装向导按哪个端点取网络列表，必须实时反映设置切换。
	c.Header(`Cache-Control`, `no-store`)
	probe := containersvc.Probe(``)
	cfg := containersettings.RuntimeGet()
	state := runtimeState{
		Endpoint:               probe.Endpoint,
		Kind:                   probe.Kind,
		Owner:                  probe.Owner,
		Reachable:              probe.Reachable,
		Version:                probe.Version,
		APIVersion:             probe.APIVersion,
		Message:                probe.Message,
		DockerOnlyCapabilities: strings.EqualFold(probe.Kind, settingsdata.KindDocker),
		ImageManagement:        !strings.EqualFold(probe.Kind, settingsdata.KindLXC),
		// LXC 也有“网络”可看：宿主机桥接口（桥名 / IPv4 / 接入容器数），
		// 但没有 Docker 语义的创建与删除，由 NetworkWrite 单独控制。
		NetworkManagement:  true,
		NetworkWrite:       !strings.EqualFold(probe.Kind, settingsdata.KindLXC),
		VolumeManagement:   !strings.EqualFold(probe.Kind, settingsdata.KindLXC),
		ComposeManagement:  !strings.EqualFold(probe.Kind, settingsdata.KindLXC),
		ContainerCreate:    !strings.EqualFold(probe.Kind, settingsdata.KindLXC),
		LXCContainerCreate: strings.EqualFold(probe.Kind, settingsdata.KindLXC),
		ContainerExport:    !strings.EqualFold(probe.Kind, settingsdata.KindLXC),
		ContainerClean:     !strings.EqualFold(probe.Kind, settingsdata.KindLXC),
		BuilderManagement:  strings.EqualFold(probe.Kind, settingsdata.KindDocker),
	}
	if strings.Compare(state.Endpoint, ``) == 0 {
		state.Endpoint = cfg.Endpoint
		state.Kind = cfg.Kind
	}
	response.Success(c, "操作成功", state)
}

// requireDockerOnly 在服务端拦截 Docker 专属操作，返回 false 时路由已写出错误响应。
// 只靠前端隐藏入口不够，直接调 API 也必须被拒绝。
// Kiri / Podman 无 daemon.json 与安全重启语义，同 Docker 专属能力一起拦截；
// 引擎未确定（如多引擎未显式选择）时同样拒绝并给出选择指引。
func requireDockerOnly(c *gin.Context) bool {
	_, kind, err := containersvc.ResolveEndpoint()
	if err != nil {
		response.BadRequest(c, `容器引擎未确定：`+err.Error())
		return false
	}
	if strings.EqualFold(kind, settingsdata.KindDocker) {
		return true
	}
	response.BadRequest(c, `当前容器引擎为 `+containersettings.KindLabel(kind)+
		`：Docker daemon.json 配置与安全重启不可用`)
	return false
}

// requireNetworkWrite 在 LXC 引擎下拒绝 Docker 网络写操作：面板无法也不应
// 代替宿主机网络配置去增删桥接口，直接给出手动配置指引。
func requireNetworkWrite(c *gin.Context) bool {
	_, kind, err := containersvc.ResolveEndpoint()
	if err == nil && strings.EqualFold(kind, settingsdata.KindLXC) {
		response.BadRequest(c, `LXC 引擎的网络即宿主机桥接口（vmbr0 / lxcbr0 等），`+
			`请使用系统网络设置创建或修改桥，面板只提供只读视图`)
		return false
	}
	return true
}

// requireDockerOnlyRead 是 requireDockerOnly 的只读版：引擎已确定为非 Docker 时
// 同样拒绝（Docker 专属内容），但引擎未确定时放行进 handler，由服务层降级为
// 占位结果，保证配置页在引擎异常时也能打开（状态显示「未知」而非整页报错）。
func requireDockerOnlyRead(c *gin.Context) bool {
	_, kind, err := containersvc.ResolveEndpoint()
	if err != nil || strings.EqualFold(kind, settingsdata.KindDocker) {
		return true
	}
	response.BadRequest(c, `当前容器引擎为 `+containersettings.KindLabel(kind)+
		`：Docker 专属信息不可用`)
	return false
}

// requireKiri 是 requireDockerOnly 的反向门禁：Kiri 专属配置只对 Kiri 引擎开放，
// Docker 模式下直接调接口也会被拒绝，避免误写 Kiri 的 daemon.json。
func requireKiri(c *gin.Context) bool {
	_, kind, err := containersvc.ResolveEndpoint()
	if err == nil && strings.EqualFold(kind, settingsdata.KindKiri) {
		return true
	}
	response.BadRequest(c, `当前容器引擎不是 Kiri：Kiri 专属配置不可用`)
	return false
}
