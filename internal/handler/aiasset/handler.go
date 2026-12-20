// Package aiasset AI 平台资产域 gin 路由处理（需登录）。
package aiasset

import (
	"errors"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	aiassetsvc "cnb.cool/liumou178/GoPanel/internal/service/aiasset"
	"cnb.cool/liuyi178/library/response"
)

// Handler AI 平台资产处理器。
type Handler struct {
	svc *aiassetsvc.Service
}

// New 创建处理器。
func New(svc *aiassetsvc.Service) *Handler { return &Handler{svc: svc} }

// Register 注册资产路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`/platforms`, h.PlatformList)
	g.POST(`/platforms`, h.PlatformSave)
	g.DELETE(`/platforms/:uuid`, h.PlatformDelete)
	g.POST(`/platforms/:uuid/sync-models`, h.PlatformSyncModels)
	// 官方 /models 实时探测（不落库）：账户表单填模型时取候选
	g.POST(`/platforms/:uuid/models`, h.PlatformProbeModels)
	g.GET(`/accounts`, h.AccountList)
	g.POST(`/accounts`, h.AccountSave)
	g.DELETE(`/accounts/:uuid`, h.AccountDelete)
	g.POST(`/accounts/:uuid/verify`, h.AccountVerify)
	g.POST(`/status/refresh`, h.StatusRefresh)
	g.POST(`/status/refresh-all`, h.StatusRefreshAll)
}

// writeError 把业务哨兵错误映射为统一响应。
func writeError(c *gin.Context, err error) {
	if err == nil {
		return
	}
	_ = c.Error(err)
	switch {
	case errors.Is(err, berrors.ErrNotFound) || errors.Is(err, aiassetsvc.ErrNotFound):
		response.NotFound(c, err.Error())
	case errors.Is(err, berrors.ErrConflict) || errors.Is(err, aiassetsvc.ErrInUse):
		response.BadRequest(c, err.Error())
	case errors.Is(err, aiassetsvc.ErrInvalidInput) ||
		errors.Is(err, aiassetsvc.ErrKeyMissing) ||
		errors.Is(err, aiassetsvc.ErrNotVerified):
		response.BadRequest(c, err.Error())
	default:
		httperr.Internal(c, err)
	}
}

// bindJSON 绑定 JSON 请求体，失败统一回 400。
func bindJSON(c *gin.Context, target any) bool {
	if err := c.ShouldBindJSON(target); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return false
	}
	return true
}
