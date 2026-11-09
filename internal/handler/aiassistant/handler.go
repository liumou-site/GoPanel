// Package aiassistant AI 运维助手域 gin 路由处理（需登录）。
//
// 前端永不接触 API Key：配置、模型清单、测试连接、对话与命令执行全部由后端代理。
package aiassistant

import (
	"errors"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/response"
	aiassistantsvc "cnb.cool/liumou178/GoPanel/internal/service/aiassistant"
)

// Handler AI 助手域路由处理器。
type Handler struct {
	svc *aiassistantsvc.Service
}

// New 创建 AI 助手处理器（配置缓存与审批凭证在同一服务实例内共享）。
func New() *Handler { return &Handler{svc: aiassistantsvc.NewService()} }

// Register 注册 /ai 下的全部业务路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`/config`, h.ConfigList)
	g.POST(`/config`, h.ConfigSave)
	g.PUT(`/config/:id`, h.ConfigUpdate)
	g.DELETE(`/config/:id`, h.ConfigDelete)
	g.PUT(`/config/:id/activate`, h.ConfigActivate)
	g.POST(`/models`, h.Models)
	g.POST(`/test`, h.Test)
	g.POST(`/chat`, h.Chat)
	g.GET(`/context/panel`, h.PanelContext)
	g.POST(`/context/file`, h.FileContext)
	g.POST(`/commands/execute`, h.ExecuteCommand)
}

// writeError 按服务错误类型转成统一 HTTP 错误响应。
func writeError(c *gin.Context, err error) {
	if err == nil {
		return
	}
	_ = c.Error(err)
	switch {
	case errors.Is(err, aiassistantsvc.ErrNotFound):
		response.NotFound(c, err.Error())
	case errors.Is(err, aiassistantsvc.ErrInvalidInput),
		errors.Is(err, aiassistantsvc.ErrKeyMissing),
		errors.Is(err, aiassistantsvc.ErrNoActive):
		response.BadRequest(c, err.Error())
	default:
		response.ServerError(c, err.Error())
	}
}

// bindJSON 绑定 JSON 请求体，失败时统一回 400。
func bindJSON(c *gin.Context, target any) bool {
	if err := c.ShouldBindJSON(target); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return false
	}
	return true
}
