// Package mcp GoPanel 的 MCP（Model Context Protocol）端点。
//
// 传输：Streamable HTTP（无状态 JSON-RPC），客户端 POST /api/mcp。
// 鉴权：复用系统 API Key（X-API-Key 头或 Authorization: Bearer <key>），
// 与面板其它外部接入一致地受「API Key 开关 + 每 Key IP 白名单 + 安全入口」约束。
// 工具：panel_overview（面板只读概览）/ db_query（API Key 禁用）/ api_request
// （按 Key 业务权限经内部调用守卫校验），与 AI 助手对话内的数据工具共用实现。
package mcp

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/middleware"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	aiassistantsvc "cnb.cool/liumou178/GoPanel/internal/service/aiassistant"
	"cnb.cool/liumou178/GoPanel/internal/service/apikey"
)

// MCP 协议常量。
const (
	protocolVersion = `2024-11-05`
	serverName      = `GoPanel`
)

// JSON-RPC 错误码。
const (
	errParse      = -32700
	errInvalid    = -32600
	errMethod     = -32601
	errInternal   = -32603
	errAuthNeeded = -32001
)

// rpcRequest JSON-RPC 2.0 请求。
type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

// rpcResponse JSON-RPC 2.0 响应。
type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// rpcError JSON-RPC 2.0 错误对象。
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Handler MCP 端点处理器。
type Handler struct {
	svc *aiassistantsvc.Service
}

// New 创建 MCP 处理器（与 AI 助手共用服务实现与权限开关）。
func New() *Handler { return &Handler{svc: aiassistantsvc.NewService()} }

// Register 注册 /mcp 路由（挂在 EntranceGuard 之后的 api 组上）。
// 同时注册带尾斜杠版本，避免客户端直接 POST /api/mcp 被 301 重定向改变语义。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.POST(``, h.Handle)
	g.POST(`/`, h.Handle)
}

// Handle 处理一次 JSON-RPC 调用（无状态：不维护会话与 SSE）。
func (h *Handler) Handle(c *gin.Context) {
	uid, keyID := h.authIdentity(c)
	if strings.Compare(uid, ``) == 0 {
		writeRPC(c, http.StatusUnauthorized, &rpcResponse{Error: &rpcError{
			Code: errAuthNeeded, Message: `API Key 无效、未启用或来源 IP 不在白名单`,
		}})
		return
	}
	req := &rpcRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		writeRPC(c, http.StatusBadRequest, &rpcResponse{Error: &rpcError{
			Code: errParse, Message: `请求体不是合法的 JSON-RPC：` + err.Error(),
		}})
		return
	}
	if len(req.ID) == 0 { // 通知类消息：无 ID，接受但不响应
		c.Status(http.StatusAccepted)
		return
	}
	if strings.Compare(req.JSONRPC, ``) != 0 && strings.Compare(req.JSONRPC, `2.0`) != 0 {
		writeRPC(c, http.StatusOK, &rpcResponse{ID: req.ID, Error: &rpcError{
			Code: errInvalid, Message: `jsonrpc 字段必须为 "2.0"`,
		}})
		return
	}
	result, rpcErr := h.dispatch(uid, keyID, req.Method, req.Params)
	if rpcErr != nil {
		writeRPC(c, http.StatusOK, &rpcResponse{ID: req.ID, Error: rpcErr})
		return
	}
	writeRPC(c, http.StatusOK, &rpcResponse{ID: req.ID, Result: result})
}

// dispatch 分发 JSON-RPC 方法。
func (h *Handler) dispatch(uid, keyID, method string, params json.RawMessage) (any, *rpcError) {
	switch method {
	case `initialize`:
		return map[string]any{
			`protocolVersion`: protocolVersion,
			`capabilities`:    map[string]any{`tools`: map[string]any{}},
			`serverInfo`:      map[string]any{`name`: serverName, `version`: panelVersion()},
		}, nil
	case `notifications/initialized`, `initialized`:
		return map[string]any{}, nil
	case `ping`:
		return map[string]any{}, nil
	case `tools/list`:
		return h.listTools(keyID), nil
	case `tools/call`:
		return h.callTool(uid, keyID, params)
	default:
		return nil, &rpcError{Code: errMethod, Message: `未知方法：` + method}
	}
}

// authIdentity 返回当前请求用户与 API Key 标识：优先取 AuthRequired 已认证的
// 上下文（会话 / Bearer 令牌 / API Key 均已通过统一认证链），仅当 MCP 被
// 单独挂载时才回退到自己校验 API Key。
func (h *Handler) authIdentity(c *gin.Context) (uid, keyID string) {
	if uid := c.GetString(middleware.CtxUserID); strings.Compare(uid, ``) != 0 {
		return uid, c.GetString(middleware.CtxAPIKeyID)
	}
	key := strings.TrimSpace(c.GetHeader(apikey.HeaderName))
	if strings.Compare(key, ``) == 0 {
		auth := c.GetHeader(`Authorization`)
		if len(auth) > 7 && strings.EqualFold(auth[:7], `Bearer `) {
			key = strings.TrimSpace(auth[7:])
		}
	}
	if strings.Compare(key, ``) == 0 {
		return ``, ``
	}
	identity, ok := apikey.VerifyIdentity(key, c.ClientIP())
	if !ok {
		return ``, ``
	}
	return identity.User, identity.KeyID
}

// writeRPC 统一写 JSON-RPC 响应（错误也走统一信封便于排障）。
func writeRPC(c *gin.Context, status int, resp *rpcResponse) {
	c.Header(`Content-Type`, `application/json; charset=utf-8`)
	c.Status(status)
	if err := json.NewEncoder(c.Writer).Encode(resp); err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "MCP 响应编码失败", err)
	}
}
