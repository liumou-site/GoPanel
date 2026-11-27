// runtime.go 容器运行时状态与 Docker 专属能力门禁辅助。
package container

import (
	"github.com/gin-gonic/gin"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
	"cnb.cool/liumou178/GoPanel/internal/response"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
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
}

// Runtime 查询当前引擎与连通状态（显式调用，读路径不额外探测）。
//
// @Summary 容器引擎运行状态
// @Description 返回当前生效的引擎端点、类型、版本、连通状态与 Docker 专属能力开关
// @Tags container
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/container/runtime [get]
func (h *Handler) Runtime(c *gin.Context) {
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
		DockerOnlyCapabilities: probe.Kind == settingsdata.KindDocker,
	}
	if state.Endpoint == `` {
		state.Endpoint = cfg.Endpoint
		state.Kind = cfg.Kind
	}
	response.OK(c, state)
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
	if kind == settingsdata.KindDocker {
		return true
	}
	response.BadRequest(c, `当前容器引擎为 `+containersettings.KindLabel(kind)+
		`：Docker daemon.json 配置与安全重启不可用`)
	return false
}

// requireDockerOnlyRead 是 requireDockerOnly 的只读版：引擎已确定为非 Docker 时
// 同样拒绝（Docker 专属内容），但引擎未确定时放行进 handler，由服务层降级为
// 占位结果，保证配置页在引擎异常时也能打开（状态显示「未知」而非整页报错）。
func requireDockerOnlyRead(c *gin.Context) bool {
	_, kind, err := containersvc.ResolveEndpoint()
	if err != nil || kind == settingsdata.KindDocker {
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
	if err == nil && kind == settingsdata.KindKiri {
		return true
	}
	response.BadRequest(c, `当前容器引擎不是 Kiri：Kiri 专属配置不可用`)
	return false
}
