// Package aiassistant AI 运维助手域 gin 路由处理（需登录）。
//
// 前端永不接触 API Key：配置、模型清单、测试连接、对话与命令执行全部由后端代理。
package aiassistant

import (
	"errors"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	"github.com/gin-gonic/gin"

	aiassetsvc "cnb.cool/liumou178/GoPanel/internal/service/aiasset"
	aiassistantsvc "cnb.cool/liumou178/GoPanel/internal/service/aiassistant"
	"cnb.cool/liuyi178/library/response"
)

// Handler AI 助手域路由处理器。
type Handler struct {
	svc *aiassistantsvc.Service
}

// New 创建 AI 助手处理器（配置缓存与审批凭证在同一服务实例内共享）。
func New() *Handler { return &Handler{svc: aiassistantsvc.NewService()} }

// Register 注册 /ai 下的全部业务路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	// 配置改为「绑定已有 AI 平台账户」；旧 /ai/config CRUD 已下线，旧 KV 数据保留但不读取。
	g.GET(`/binding`, h.Binding)
	g.PUT(`/binding`, h.BindingSave)
	g.POST(`/models`, h.Models)
	g.POST(`/test`, h.Test)
	g.POST(`/chat`, h.Chat)
	g.GET(`/context/panel`, h.PanelContext)
	g.POST(`/context/file`, h.FileContext)
	g.POST(`/commands/execute`, h.ExecuteCommand)
	// 数据工具（对话内 db_query / api_request 与 MCP 共用）权限开关
	g.GET(`/tools/settings`, h.ToolSettings)
	g.PUT(`/tools/settings`, h.ToolSettingsSave)
}

// writeError 按服务错误类型转成统一 HTTP 错误响应。
func writeError(c *gin.Context, err error) {
	if err == nil {
		return
	}
	_ = c.Error(err)
	switch {
	case errors.Is(err, aiassistantsvc.ErrNotFound),
		errors.Is(err, aiassetsvc.ErrNotFound):
		response.NotFound(c, err.Error())
	case errors.Is(err, aiassistantsvc.ErrInvalidInput),
		errors.Is(err, aiassistantsvc.ErrKeyMissing),
		errors.Is(err, aiassistantsvc.ErrNoActive),
		errors.Is(err, aiassetsvc.ErrNoBinding),
		errors.Is(err, aiassetsvc.ErrNotVerified),
		errors.Is(err, aiassetsvc.ErrInvalidInput),
		errors.Is(err, aiassetsvc.ErrKeyMissing),
		errors.Is(err, aiassetsvc.ErrInUse):
		response.BadRequest(c, err.Error())
	default:
		httperr.Internal(c, err)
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
