package store

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liuyi178/library/response"
	storesvc "cnb.cool/liumou178/GoPanel/internal/service/store"
)

// InstalledAIBinding 更换已安装应用的 AI 平台账户绑定。
//
// @Summary 更换已安装应用的 AI 账户绑定
// @Description 仅允许绑定已验证账户；重写 .env 中的密钥/地址/模型变量并回写安装记录（docker 应用需重启后生效）
// @Tags store
// @Accept json
// @Produce json
// @Param id path int true "安装ID"
// @Param body body storesvc.InstalledAIBindingForm true "账户 UUID 与模型"
// @Success 200 {object} response.Response "操作成功"
// @Router /store/installed/{id}/ai-binding [put]
func (h *Handler) InstalledAIBinding(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	form := &storesvc.InstalledAIBindingForm{}
	if err := c.ShouldBindJSON(form); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	view, err := h.svc.SwitchInstalledAIBinding(id, form)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", view)
}
