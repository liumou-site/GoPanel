// kiri_config.go Kiri 引擎专属配置路由（仅 Kiri 模式可访问）。
package container

import (
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"github.com/gin-gonic/gin"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
	"cnb.cool/liuyi178/library/response"
)

// KiriConfigGet 读取 Kiri 引擎的镜像源、不安全仓库与安全策略配置。
//
// @Summary Kiri 引擎配置
// @Description 读取 Kiri daemon 服务 HOME 下 ~/.kiri/daemon.json 中由面板管理的字段，以及面板保存的镜像拉取安全策略
// @Tags container
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/kiri_config [get]
func (h *Handler) KiriConfigGet(c *gin.Context) {
	if !requireKiri(c) {
		return
	}
	cfg, err := containersettings.KiriConfigGet()
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", cfg)
}

// KiriConfigSave 保存 Kiri 引擎配置；Kiri 自动热加载，无需重启。
//
// @Summary 更新 Kiri 引擎配置
// @Description 写入 registry-mirrors、insecure-registries 与镜像拉取安全策略，保留 daemon.json 中其它字段
// @Tags container
// @Accept json
// @Produce json
// @Param body body settingsdata.SaveKiriConfigRequest true "Kiri 配置"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数错误"
// @Router /manager/container/kiri_config [put]
func (h *Handler) KiriConfigSave(c *gin.Context) {
	if !requireKiri(c) {
		return
	}
	var req settingsdata.SaveKiriConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误`)
		return
	}
	cfg, err := containersettings.KiriConfigSave(req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", cfg)
}
