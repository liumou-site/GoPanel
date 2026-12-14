// Package upgrade 更新通道域 gin 路由处理（查询 / 切换更新检测通道）。
package upgrade

import (
	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"

	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
	"cnb.cool/liumou178/GoPanel/internal/service/upgrade"
)

// Channel 查询当前更新通道。
//
// @Summary 查询更新通道
// @Description 返回当前更新检测使用的通道：stable（稳定版，只检测正式发布版本）/ dev（开发版，包含预发布版本）
// @Tags upgrade
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /upgrade/channel [get]
func (h *Handler) Channel(c *gin.Context) {
	channel := h.svc.Channel()
	response.Success(c, "操作成功", upgradedata.ChannelResponse{
		Channel: channel,
		Label:   upgrade.ChannelLabel(channel),
	})
}

// SetChannel 切换更新通道。
//
// @Summary 切换更新通道
// @Description 设置更新检测通道并持久化（stable 只检测正式版；dev 包含预发布版本，可提前体验新功能），切换后再次检查更新即按新通道检测
// @Tags upgrade
// @Accept json
// @Produce json
// @Param body body object true "通道参数（channel: stable / dev）"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数错误 / 通道无效"
// @Router /upgrade/channel [post]
func (h *Handler) SetChannel(c *gin.Context) {
	var req struct {
		Channel string `json:"channel"` // 目标通道：stable / dev
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	channel, err := h.svc.SetChannel(req.Channel)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", upgradedata.ChannelResponse{
		Channel: channel,
		Label:   upgrade.ChannelLabel(channel),
	})
}
