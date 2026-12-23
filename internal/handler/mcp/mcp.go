// Package mcp GoPanel 的 MCP（Model Context Protocol）端点。
//
// 传输：Streamable HTTP（无状态 JSON-RPC 2.0），客户端 POST /api/mcp。
// 鉴权：复用系统 API Key（X-API-Key 头或 Authorization: Bearer <key>），
// 与面板其它外部接入一致地受「API Key 开关 + 每 Key IP 白名单 + 安全入口」约束。
// 工具：panel_overview（面板只读概览）/ db_query / api_request（只读 GET）/
// app_logs / container_logs / notifications / panel_api（MCP 管理接口，需显式开启）。
package mcp

import (
	"bytes"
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
	g.GET(``, h.MethodNotAllowed)
	g.GET(`/`, h.MethodNotAllowed)
}

// MethodNotAllowed 无状态 JSON-RPC 端点不提供 SSE 流订阅，GET 明确返回 405。
func (h *Handler) MethodNotAllowed(c *gin.Context) {
	c.Header(`Allow`, `POST`)
	writeRPC(c, http.StatusMethodNotAllowed, &rpcResponse{Error: &rpcError{
		Code: errInvalid, Message: `MCP 端点仅支持 POST JSON-RPC（无状态 Streamable HTTP）`,
	}})
}

// Handle 处理一次 JSON-RPC 调用（无状态：不维护会话与 SSE；兼容单请求与批量请求）。
func (h *Handler) Handle(c *gin.Context) {
	uid, keyID := h.authIdentity(c)
	if strings.Compare(uid, ``) == 0 {
		writeRPC(c, http.StatusUnauthorized, &rpcResponse{Error: &rpcError{
			Code: errAuthNeeded, Message: `API Key 无效、未启用或来源 IP 不在白名单`,
		}})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	raw, err := c.GetRawData()
	if err != nil {
		writeRPC(c, http.StatusBadRequest, &rpcResponse{Error: &rpcError{
			Code: errParse, Message: `读取请求体失败：` + err.Error(),
		}})
		return
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		writeRPC(c, http.StatusBadRequest, &rpcResponse{Error: &rpcError{
			Code: errParse, Message: `请求体为空`,
		}})
		return
	}
	if raw[0] == '[' {
		h.handleBatch(c, uid, keyID, raw)
		return
	}
	req := &rpcRequest{}
	if err = json.Unmarshal(raw, req); err != nil {
		writeRPC(c, http.StatusBadRequest, &rpcResponse{Error: &rpcError{
			Code: errParse, Message: `请求体不是合法的 JSON-RPC：` + err.Error(),
		}})
		return
	}
	if resp, notification := h.processRPC(uid, keyID, req); notification {
		c.Status(http.StatusAccepted)
		return
	} else {
		writeRPC(c, http.StatusOK, resp)
	}
}

// processRPC 执行单条请求；notification=true 表示无 ID 通知、不写响应。
func (h *Handler) processRPC(uid, keyID string, req *rpcRequest) (*rpcResponse, bool) {
	if len(req.ID) == 0 {
		return nil, true
	}
	if strings.Compare(req.JSONRPC, ``) != 0 && strings.Compare(req.JSONRPC, `2.0`) != 0 {
		return &rpcResponse{ID: req.ID, Error: &rpcError{
			Code: errInvalid, Message: `jsonrpc 字段必须为 "2.0"`,
		}}, false
	}
	result, rpcErr := h.dispatch(uid, keyID, req.Method, req.Params)
	if rpcErr != nil {
		return &rpcResponse{ID: req.ID, Error: rpcErr}, false
	}
	return &rpcResponse{ID: req.ID, Result: result}, false
}

// dispatch 分发 JSON-RPC 方法。
func (h *Handler) dispatch(uid, keyID, method string, params json.RawMessage) (any, *rpcError) {
	switch method {
	case `initialize`:
		return h.initializeResult(params), nil
	case `notifications/initialized`, `initialized`, `notifications/cancelled`:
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
	writeJSON(c, status, resp)
}

// writeJSON 写 JSON 响应；编码失败时补充错误日志。
func writeJSON(c *gin.Context, status int, payload any) {
	c.Header(`Content-Type`, `application/json; charset=utf-8`)
	c.Status(status)
	if err := json.NewEncoder(c.Writer).Encode(payload); err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "MCP 响应编码失败", err)
	}
}
