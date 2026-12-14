// 应用商店应用：渠道镜像地址预览（安装向导第 1 步实时展示实际拉取地址）。
package store

import (
	"github.com/gin-gonic/gin"

	storesvc "cnb.cool/liumou178/GoPanel/internal/service/store"
	"cnb.cool/liuyi178/library/response"
)

// AppChannelImage 渲染所选渠道的完整镜像地址（安装向导第 1 步实时展示）。
//
// @Summary 渠道镜像地址预览
// @Description 按渠道、当前填写参数与选定版本 tag 渲染完整镜像地址（含镜像源 / 仓库 / 标签）；version 非空时覆盖 STORE_APP_VERSION，预览地址与实际安装一致；不校验必填参数、不解析数据库与挂载，参数未填全时返回带占位的结果
// @Tags store
// @Produce json
// @Param id path int true "应用ID"
// @Success 200 {object} response.Response{data=storesvc.StoreChannelImageView} "操作成功"
// @Failure 400 {object} response.Response "参数错误"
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
	view, err := h.svc.PreviewStoreChannelImageTag(app, form.Channel, form.Values, form.Version)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", view)
}
