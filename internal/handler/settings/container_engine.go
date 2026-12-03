// container_engine.go 系统设置「容器引擎」组的读写路由（/manager/settings/container_engine）。
//
// 支持 Docker / Kiri / Podman / nerdctl（nerdctl 经面板内置 Docker API 适配桥接入）；
// 检测到多个引擎且用户未显式选择时，要求先选择默认引擎。
// 保存后立刻让 Docker 服务侧的概览与 daemon 状态缓存失效，
// 下一次读取会按新端点重采，无需重启面板或改环境变量。
package settings

import (
	"strings"

	"github.com/gin-gonic/gin"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
	"cnb.cool/liumou178/GoPanel/internal/response"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
)

// containerEngineOverview 设置页「容器引擎」总览：已保存设置 + 本机探测结果。
type containerEngineOverview struct {
	settingsdata.RuntimeSettings
	// Engines 本机已知引擎候选及 socket 存在性（docker / kiri / podman / nerdctl）。
	Engines []settingsdata.EngineCandidate `json:"engines"`
	// RequiresChoice 检测到多个引擎且用户尚未显式选择默认引擎；
	// 为 true 时容器接口会拒绝服务，直到用户保存选择。
	RequiresChoice bool `json:"requires_choice"`
}

// ContainerEngineGet 读取容器引擎设置。
//
// @Summary 容器引擎设置查询
// @Description 返回面板纳管容器时使用的 Docker Engine API 兼容端点、引擎类型、本机引擎候选列表与是否需要显式选择
// @Tags settings
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/settings/container_engine [get]
func (h *Handler) ContainerEngineGet(c *gin.Context) {
	cfg := containersettings.RuntimeGet()
	response.OK(c, containerEngineOverview{
		RuntimeSettings: cfg,
		Engines:         containersettings.DetectEngines(),
		RequiresChoice:  containersettings.RequiresEngineChoice(),
	})
}

// ContainerEngineSave 保存容器引擎设置。
//
// @Summary 保存容器引擎设置
// @Description 保存后新端点立即生效；留空恢复默认 Docker 端点。端点仅限 unix:///绝对路径 或 tcp://主机:端口
// @Tags settings
// @Produce json
// @Param body body settingsdata.SaveRuntimeRequest true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "端点或引擎类型不合法"
// @Router /manager/settings/container_engine [post]
func (h *Handler) ContainerEngineSave(c *gin.Context) {
	req := &settingsdata.SaveRuntimeRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	// 先按「引擎类型 + 端点」收敛：用户切换类型但端点仍是旧引擎 socket 时，
	// 自动换成该类型的默认 socket，避免出现「连 Docker 却标成 LXC」的错配。
	endpoint, kind, nerr := containersettings.NormalizeEndpointAndKind(req.Endpoint, req.Kind)
	if nerr != nil {
		response.BadRequest(c, nerr.Error())
		return
	}
	req.Endpoint, req.Kind = endpoint, kind
	probeEndpoint := strings.TrimSpace(req.Endpoint)
	if probeEndpoint != `` {
		probe := containersvc.Probe(probeEndpoint)
		if !probe.Reachable {
			response.BadRequest(c, `引擎不可达：`+probe.Message)
			return
		}
		if probe.Kind != `` && req.Kind != `` && !strings.EqualFold(probe.Kind, req.Kind) {
			response.BadRequest(c, `引擎类型与端点不匹配：选择的是 `+req.Kind+`，端点实际是 `+probe.Kind)
			return
		}
	}
	cfg, err := containersettings.RuntimeSave(*req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	// 引擎切换后先失效端点解析缓存（否则同步预热会命中旧端点的缓存结果），
	// 再清旧引擎的概览、daemon 状态与容器归属缓存避免串台，并同步采一轮
	// 新引擎的基础快照，保证返回时概览已是新引擎数据。
	containersvc.ResetEndpointResolutionCache()
	containersvc.Svc.RefreshAfterEngineSwitch()
	containersvc.ResetContainerRouting()
	containersettings.ResetEndpointAccessibilityCache()
	response.OK(c, cfg)
}

// ContainerEngineProbe 测试容器引擎连通性（不修改当前设置）。
//
// @Summary 测试容器引擎连接
// @Description 对指定端点做一次 Ping/版本探测；留空表示测试当前生效端点
// @Tags settings
// @Produce json
// @Param body body settingsdata.SaveRuntimeRequest false "待测试端点（可为空）"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/settings/container_engine/probe [post]
func (h *Handler) ContainerEngineProbe(c *gin.Context) {
	req := &settingsdata.SaveRuntimeRequest{}
	_ = c.ShouldBindJSON(req) // 允许空 body：测试当前端点
	response.OK(c, containersvc.Probe(req.Endpoint))
}
