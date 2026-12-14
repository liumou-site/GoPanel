package aiassistant

import (
	"github.com/gin-gonic/gin"

	aiassetdata "cnb.cool/liumou178/GoPanel/internal/model/aiasset"
	"cnb.cool/liuyi178/library/response"
	aiassetsvc "cnb.cool/liumou178/GoPanel/internal/service/aiasset"
)

// Binding 查询运维助手当前绑定的 AI 平台账户。
//
// @Summary AI 助手绑定账户
// @Description 返回当前绑定账户及其连接状态、余额；未绑定时 account 为空
// @Tags aiassistant
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /ai/binding [get]
func (h *Handler) Binding(c *gin.Context) {
	view, err := aiassetsvc.Svc.BindingView()
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, "操作成功", view)
}

// BindingSave 切换运维助手使用的账户。
//
// @Summary 切换 AI 助手绑定账户
// @Description 仅允许绑定已验证且启用的账户；account_uuid 为空表示解除绑定
// @Tags aiassistant
// @Accept json
// @Produce json
// @Param body body aiassetdata.BindingRequest true "账户 UUID"
// @Success 200 {object} response.Response "操作成功"
// @Router /ai/binding [put]
func (h *Handler) BindingSave(c *gin.Context) {
	req := &aiassetdata.BindingRequest{}
	if !bindJSON(c, req) {
		return
	}
	if err := aiassetsvc.Svc.SetBinding(req.AccountUuid); err != nil {
		writeError(c, err)
		return
	}
	view, err := aiassetsvc.Svc.BindingView()
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, "操作成功", view)
}
