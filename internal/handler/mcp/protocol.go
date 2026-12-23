package mcp

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
)

// protocol.go MCP 协议适配：协议版本协商与 JSON-RPC 批量请求处理。

// supportedProtocolVersions 服务端兼容的 MCP 协议版本（initialize 时按客户端请求协商）。
var supportedProtocolVersions = map[string]struct{}{
	`2025-06-18`: {},
	`2025-03-26`: {},
	`2024-11-05`: {},
}

// handleBatch 处理 JSON-RPC 批量请求：通知项不产生响应；全部是通知时返回 202。
func (h *Handler) handleBatch(c *gin.Context, uid, keyID string, raw []byte) {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil || len(items) == 0 {
		writeRPC(c, http.StatusBadRequest, &rpcResponse{Error: &rpcError{
			Code: errInvalid, Message: `批量请求必须是非空 JSON 数组`,
		}})
		return
	}
	resps := make([]*rpcResponse, 0, len(items))
	for _, item := range items {
		req := &rpcRequest{}
		if err := json.Unmarshal(item, req); err != nil {
			resps = append(resps, &rpcResponse{Error: &rpcError{
				Code: errInvalid, Message: `请求项不是合法的 JSON-RPC：` + err.Error(),
			}})
			continue
		}
		resp, notification := h.processRPC(uid, keyID, req)
		if !notification && resp != nil {
			resps = append(resps, resp)
		}
	}
	if len(resps) == 0 {
		c.Status(http.StatusAccepted)
		return
	}
	writeJSON(c, http.StatusOK, resps)
}

// initializeParams MCP initialize 入参。
type initializeParams struct {
	ProtocolVersion string `json:"protocolVersion"`
}

// initializeResult 协商协议版本并返回服务端能力声明。
func (h *Handler) initializeResult(params json.RawMessage) map[string]any {
	version := protocolVersion
	if len(params) > 0 {
		p := &initializeParams{}
		if json.Unmarshal(params, p) == nil {
			if _, ok := supportedProtocolVersions[p.ProtocolVersion]; ok {
				version = p.ProtocolVersion
			}
		}
	}
	return map[string]any{
		`protocolVersion`: version,
		`capabilities`: map[string]any{
			`tools`: map[string]any{`listChanged`: false},
		},
		`serverInfo`: map[string]any{`name`: serverName, `version`: panelVersion()},
		`instructions`: `GoPanel MCP Server：使用 panel_overview 查看面板概览；按权限开关可使用 db_query / api_request / 日志与通知工具；` +
			`管理员开启「允许 MCP 管理面板」且 API Key 具备 mcp:write 与对应业务资源写权限时，可用 panel_api 管理容器、应用商店、网站、证书、DNS、策略与任务等业务。`,
	}
}
