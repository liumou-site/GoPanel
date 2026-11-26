// container_engine.go 系统设置「容器引擎」组的读写路由（/manager/settings/container_engine）。
//
// 保存后立刻让 Docker 服务侧的概览与 daemon 状态缓存失效，
// 下一次读取会按新端点重采，无需重启面板或改环境变量。
package settings

import (
	"strings"

	"github.com/gin-gonic/gin"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/docker"
	"cnb.cool/liumou178/GoPanel/internal/response"
	dockersvc "cnb.cool/liumou178/GoPanel/internal/service/docker"
	dockersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/docker"
)

// ContainerEngineGet 读取容器引擎设置。
//
// @Summary 容器引擎设置查询
// @Description 返回面板纳管容器时使用的 Docker Engine API 兼容端点与引擎类型
// @Tags settings
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/settings/container_engine [get]
func (h *Handler) ContainerEngineGet(c *gin.Context) {
	response.OK(c, dockersettings.RuntimeGet())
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
	if strings.TrimSpace(req.Endpoint) != `` {
		probe := dockersvc.Probe(req.Endpoint)
		if !probe.Reachable {
			response.BadRequest(c, `引擎不可达：`+probe.Message)
			return
		}
	}
	cfg, err := dockersettings.RuntimeSave(*req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	// 引擎切换后清掉旧引擎的概览与 daemon 状态缓存，避免串台。
	dockersvc.Svc.InvalidateStaticInfo()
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
	response.OK(c, dockersvc.Probe(req.Endpoint))
}
