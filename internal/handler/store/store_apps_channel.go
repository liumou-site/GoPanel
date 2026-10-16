// 应用商店应用：渠道镜像地址预览（安装向导第 1 步实时展示实际拉取地址）。
package store

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	storesvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/store"
)

// AppChannelImage 渲染所选渠道的完整镜像地址（安装向导第 1 步实时展示）。
//
// @Summary 渠道镜像地址预览
// @Description 按渠道与当前填写参数渲染完整镜像地址（含镜像源 / 仓库 / 标签）；不校验必填参数、不解析数据库与挂载，参数未填全时返回带占位的结果
// @Tags store
// @Produce json
// @Param id path int true "应用ID"
// @Success 200 {object} response.Body{data=storesvc.StoreChannelImageView} "操作成功"
// @Failure 400 {object} response.Body "参数错误"
// @Router /store/apps/{id}/channel-image [post]
func (h *Handler) AppChannelImage(c *gin.Context) {
	app, ok := h.appByID(c)
	if !ok {
		return
	}
	form := storesvc.StoreApplyForm{}
	if err := c.ShouldBindJSON(&form); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	view, err := h.svc.PreviewStoreChannelImage(app, form.Channel, form.Values)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, view)
}
