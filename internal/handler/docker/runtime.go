// runtime.go 容器运行时状态与 Docker 专属能力门禁辅助。
package docker

import (
	"github.com/gin-gonic/gin"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/docker"
	"cnb.cool/liumou178/GoPanel/internal/response"
	dockersvc "cnb.cool/liumou178/GoPanel/internal/service/docker"
	dockersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/docker"
)

// runtimeState 容器页顶部展示的引擎状态。
type runtimeState struct {
	Endpoint   string `json:"endpoint"`
	Kind       string `json:"kind"`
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
// @Tags docker
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/docker/runtime [get]
func (h *Handler) Runtime(c *gin.Context) {
	probe := dockersvc.Probe(``)
	cfg := dockersettings.RuntimeGet()
	state := runtimeState{
		Endpoint:               probe.Endpoint,
		Kind:                   probe.Kind,
		Reachable:              probe.Reachable,
		Version:                probe.Version,
		APIVersion:             probe.APIVersion,
		Message:                probe.Message,
		DockerOnlyCapabilities: probe.Kind != settingsdata.KindKiri,
	}
	if state.Endpoint == `` {
		state.Endpoint = cfg.Endpoint
		state.Kind = cfg.Kind
	}
	response.OK(c, state)
}

// dockerOnlyAllowed 判定当前引擎是否为原生 Docker（Kiri 下 Docker 专属操作拒绝）。
// 端点解析失败时按 Docker 兼容处理，避免既有部署因异常配置被锁死。
func dockerOnlyAllowed() bool {
	_, kind, err := dockersvc.ResolveEndpoint()
	return err != nil || kind != settingsdata.KindKiri
}

// requireDockerOnly 在服务端拦截 Docker 专属操作，返回 false 时路由已写出错误响应。
// 只靠前端隐藏入口不够，直接调 API 也必须被拒绝。
func requireDockerOnly(c *gin.Context) bool {
	if dockerOnlyAllowed() {
		return true
	}
	response.BadRequest(c, `当前容器引擎为 Kiri：Docker daemon.json 配置与安全重启不可用，请在「配置」Tab 修改 Kiri 设置`)
	return false
}

// requireKiri 是 requireDockerOnly 的反向门禁：Kiri 专属配置只对 Kiri 引擎开放，
// Docker 模式下直接调接口也会被拒绝，避免误写 Kiri 的 daemon.json。
func requireKiri(c *gin.Context) bool {
	_, kind, err := dockersvc.ResolveEndpoint()
	if err == nil && kind == settingsdata.KindKiri {
		return true
	}
	response.BadRequest(c, `当前容器引擎不是 Kiri：Kiri 专属配置不可用`)
	return false
}
