package aiasset

import (
	"github.com/gin-gonic/gin"

	aiassetdata "cnb.cool/liumou178/GoPanel/internal/model/aiasset"
	"cnb.cool/liuyi178/library/response"
)

// RefreshRequest 单账户刷新请求。kind 支持 all / health / quota。
type RefreshRequest struct {
	AccountUuid string `json:"account_uuid"`
	Kind        string `json:"kind"`
}

// RefreshAllRequest 全量刷新请求。
type RefreshAllRequest struct {
	Kind string `json:"kind"`
}

func normalizeKind(raw string) aiassetdata.RefreshKind {
	switch aiassetdata.RefreshKind(raw) {
	case aiassetdata.RefreshHealth:
		return aiassetdata.RefreshHealth
	case aiassetdata.RefreshQuota:
		return aiassetdata.RefreshQuota
	default:
		return aiassetdata.RefreshAll
	}
}

// StatusRefresh 刷新单个账户的状态与/或余额。
//
// @Summary 刷新单个 AI 账户状态
// @Description all=连接+余额，health=仅连接，quota=仅余额；失败信息脱敏
// @Tags aiasset
// @Accept json
// @Produce json
// @Param body body RefreshRequest true "刷新参数"
// @Success 200 {object} response.Response "操作成功"
// @Router /aiasset/status/refresh [post]
func (h *Handler) StatusRefresh(c *gin.Context) {
	req := &RefreshRequest{}
	if !bindJSON(c, req) {
		return
	}
	view, err := h.svc.RefreshOne(req.AccountUuid, normalizeKind(req.Kind))
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, "操作成功", view)
}

// StatusRefreshAll 批量刷新全部启用账户。
//
// @Summary 批量刷新 AI 账户状态
// @Description 并发检测连接与余额，单个账户失败不影响其他账户；后台另有 5 分钟定时巡检
// @Tags aiasset
// @Accept json
// @Produce json
// @Param body body RefreshAllRequest true "刷新参数"
// @Success 200 {object} response.Response "操作成功"
// @Router /aiasset/status/refresh-all [post]
func (h *Handler) StatusRefreshAll(c *gin.Context) {
	req := &RefreshAllRequest{}
	if c.Request.ContentLength > 0 && !bindJSON(c, req) {
		return
	}
	summary, err := h.svc.RefreshAll(normalizeKind(req.Kind))
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, "操作成功", summary)
}
