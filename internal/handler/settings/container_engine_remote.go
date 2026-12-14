// container_engine_remote.go 远程容器引擎纳管路由。
//
// 只纳管 tcp://主机:端口 端点；添加前先探测可达性，纳管后进入引擎候选，
// 可设为默认引擎并参与多引擎聚合。移除仅解除纳管，不影响远端服务。
package settings

import (
	"github.com/gin-gonic/gin"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
	"cnb.cool/liuyi178/library/response"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
)

// ContainerEngineRemoteAdd 添加远程引擎。
//
// @Summary 添加远程容器引擎
// @Description 校验 tcp 端点并探测连通性后纳管，纳管后可设为默认引擎
// @Tags settings
// @Accept json
// @Produce json
// @Param body body object true "引擎名称、类型与 tcp 端点"
// @Success 200 {object} response.Response "操作成功（data 为纳管条目）"
// @Failure 400 {object} response.Response "参数错误 / 引擎不可达"
// @Router /manager/settings/container_engine/remote_engines [post]
func (h *Handler) ContainerEngineRemoteAdd(c *gin.Context) {
	req := &struct {
		Label    string                        `json:"label"`
		Kind     string                        `json:"kind"`
		Endpoint string                        `json:"endpoint"`
		TLS      *settingsdata.RemoteEngineTLS `json:"tls,omitempty"`
	}{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误`)
		return
	}
	engine, err := containersettings.ValidateRemoteEngine(settingsdata.RemoteEngine{
		Label: req.Label, Kind: req.Kind, Endpoint: req.Endpoint, TLS: req.TLS,
	})
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	probe := containersvc.ProbeWithTLS(engine.Endpoint, engine.TLS)
	if !probe.Reachable {
		response.BadRequest(c, `远程引擎不可达：`+probe.Message)
		return
	}
	if err := containersettings.SaveRemoteEngine(engine); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", engine)
}

// ContainerEngineRemoteRemove 移除远程引擎纳管。
//
// @Summary 移除远程容器引擎
// @Description 按端点解除纳管，不停止远端服务
// @Tags settings
// @Accept json
// @Produce json
// @Param body body object true "引擎端点"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "端点未纳管"
// @Router /manager/settings/container_engine/remote_engines [delete]
func (h *Handler) ContainerEngineRemoteRemove(c *gin.Context) {
	req := &struct {
		Endpoint string `json:"endpoint"`
	}{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误`)
		return
	}
	if err := containersettings.RemoteEngineRemove(req.Endpoint); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}
