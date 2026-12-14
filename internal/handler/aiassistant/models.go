package aiassistant

import (
	"strings"

	"github.com/gin-gonic/gin"

	aiassistantdata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
	aiassistantsvc "cnb.cool/liumou178/GoPanel/internal/service/aiassistant"
	"cnb.cool/liuyi178/library/response"
)

// Models 获取模型清单：官方服务商代理各自官方 /models，自定义地址返回手填模式。
//
// @Summary AI 模型清单
// @Description 官方服务商从官方接口实时获取模型列表；自定义地址不提供清单，由用户手填模型名
// @Tags aiassistant
// @Produce json
// @Param body body aiassistantdata.AiDraft true "配置草稿"
// @Success 200 {object} response.Response "操作成功"
// @Router /ai/models [post]
func (h *Handler) Models(c *gin.Context) {
	draft := &aiassistantdata.AiDraft{}
	if !bindJSON(c, draft) {
		return
	}
	// 清单拉取只依赖服务商地址与密钥，允许尚未选择模型；必填性由 Test 与 Save 把关。
	rc, err := h.svc.ResolveDraft(draft)
	if err != nil {
		writeError(c, err)
		return
	}
	view := &aiassistantdata.ModelsView{
		Models: []string{}, Mode: aiassistantsvc.ModelMode(rc.Provider),
	}
	if aiassistantsvc.IsOfficial(rc.Provider) {
		models, ferr := h.svc.FetchModels(rc)
		if ferr != nil {
			writeError(c, ferr)
			return
		}
		view.Models = models
	}
	response.Success(c, "操作成功", view)
}

// Test 配置弹窗「测试连接」：验证地址、密钥与模型可用性。
//
// @Summary AI 服务测试连接
// @Description 官方服务商校验模型是否在官方清单内；自定义地址退回对话接口探测；错误摘要已脱敏
// @Tags aiassistant
// @Produce json
// @Param body body aiassistantdata.AiDraft true "配置草稿"
// @Success 200 {object} response.Response "操作成功"
// @Router /ai/test [post]
func (h *Handler) Test(c *gin.Context) {
	draft := &aiassistantdata.AiDraft{}
	if !bindJSON(c, draft) {
		return
	}
	rc, err := h.svc.ResolveDraft(draft)
	if err != nil {
		writeError(c, err)
		return
	}
	if strings.Compare(strings.TrimSpace(rc.Model), ``) == 0 {
		response.BadRequest(c, `请先填写模型名称`)
		return
	}
	response.Success(c, "操作成功", h.svc.Test(rc))
}
