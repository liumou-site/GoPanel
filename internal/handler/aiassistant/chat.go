package aiassistant

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/middleware"
	aiassistantdata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
	"cnb.cool/liumou178/GoPanel/internal/requestid"
	aiassistantsvc "cnb.cool/liumou178/GoPanel/internal/service/aiassistant"
)

// Chat 流式对话（SSE）：上游 token 流重新封装成面板自有事件，
// 流末附加快签发的命令审批凭证；错误以 error 事件收尾而非静默断连。
//
// @Summary AI 助手流式对话
// @Description 以 text/event-stream 返回 delta / commands / done / error 事件，命令仅签发审批凭证、绝不自动执行
// @Tags aiassistant
// @Produce json
// @Param body body aiassistantdata.ChatRequest true "对话请求"
// @Success 200 {object} response.Response "SSE 事件流"
// @Router /ai/chat [post]
func (h *Handler) Chat(c *gin.Context) {
	req := &aiassistantdata.ChatRequest{}
	if !bindJSON(c, req) {
		return
	}
	rc, err := h.svc.ResolvedByID(req.ConfigID)
	if err != nil {
		writeError(c, err)
		return
	}
	c.Header(`Content-Type`, `text/event-stream; charset=utf-8`)
	c.Header(`Cache-Control`, `no-cache`)
	c.Header(`Connection`, `keep-alive`)
	c.Header(`X-Accel-Buffering`, `no`)
	c.Status(http.StatusOK)
	emit := func(event aiassistantdata.StreamEvent) error {
		raw, merr := json.Marshal(event)
		if merr != nil {
			return merr
		}
		if _, werr := fmt.Fprintf(c.Writer, "data: %s\n\n", raw); werr != nil {
			return werr
		}
		c.Writer.Flush()
		return nil
	}
	err = h.svc.Chat(c.Request.Context(), aiassistantsvc.ChatOptions{
		Config: rc, Request: req,
		UserID: c.GetString(middleware.CtxUserID),
		Meta: aiassistantsvc.AuditMeta{
			Method: c.Request.Method, Path: c.FullPath(), IP: c.ClientIP(),
			UserAgent: c.Request.UserAgent(), RequestID: requestid.FromContext(c),
		},
		Emit: emit,
	})
	if err != nil {
		_ = emit(aiassistantdata.StreamEvent{Type: `error`, Message: `对话已中断，请重试`})
	}
}
