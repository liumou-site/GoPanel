package aiassistant

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/middleware"
	aiassistantdata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
	"cnb.cool/liumou178/GoPanel/internal/requestid"
	"cnb.cool/liuyi178/library/response"
	aiassistantsvc "cnb.cool/liumou178/GoPanel/internal/service/aiassistant"
)

// ExecuteCommand 用户批准后的命令执行入口：先校验服务端签发的审批凭证，
// 再过危险命令规则，最后限时受控执行并写审计。
//
// @Summary 执行已审批的 AI 建议命令
// @Description 校验一次性审批凭证与命令原文，拦截危险命令后受控执行并回传输出
// @Tags aiassistant
// @Produce json
// @Param body body aiassistantdata.ExecuteCommandRequest true "执行请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /ai/commands/execute [post]
func (h *Handler) ExecuteCommand(c *gin.Context) {
	req := &aiassistantdata.ExecuteCommandRequest{}
	if !bindJSON(c, req) {
		return
	}
	meta := aiassistantsvc.AuditMeta{
		Method: c.Request.Method, Path: c.FullPath(), IP: c.ClientIP(),
		UserAgent: c.Request.UserAgent(), RequestID: requestid.FromContext(c),
	}
	result, err := h.svc.Execute(c.GetString(middleware.CtxUserID), req, meta)
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, "操作成功", result)
}
