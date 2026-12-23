package mcp

import (
	"encoding/json"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/bootstrap"
	aiassistantsvc "cnb.cool/liumou178/GoPanel/internal/service/aiassistant"
	"cnb.cool/liumou178/GoPanel/internal/service/apikey"
)

// panelOverviewTool MCP 独有的面板概览工具（对话内该数据走自动上下文，这里显式暴露）。
const panelOverviewTool = `panel_overview`

// mcpTool tools/list 返回的工具描述。
type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

// listTools 组装工具清单：panel_overview 常驻，数据工具按权限开关透出；
// API Key 额外按业务权限过滤，避免暴露 Key 无权调用的工具。
func (h *Handler) listTools(keyID string) map[string]any {
	tools := make([]mcpTool, 0, 8)
	if strings.Compare(keyID, ``) == 0 || apikey.Authorize(keyID, `dashboard`, `read`) {
		tools = append(tools, mcpTool{
			Name:        panelOverviewTool,
			Description: `获取 GoPanel 面板只读概览：资源统计、主机负载与磁盘水位、需关注的异常（证书到期、后端节点离线、DNS 账号失败、容器未运行）与站点清单。不含任何凭据。`,
			InputSchema: map[string]any{
				`type`:       `object`,
				`properties`: map[string]any{},
			},
		})
	}
	if h.svc.MCPManageAvailable() && (strings.Compare(keyID, ``) == 0 || apikey.Authorize(keyID, `mcp`, `write`)) {
		tools = append(tools, panelAPIToolDef())
	}
	for _, def := range h.svc.ToolDefs() {
		if strings.Compare(keyID, ``) != 0 && !mcpToolVisible(keyID, def.Function.Name) {
			continue
		}
		tools = append(tools, mcpTool{
			Name:        def.Function.Name,
			Description: def.Function.Description,
			InputSchema: def.Function.Parameters,
		})
	}
	return map[string]any{`tools`: tools}
}

// mcpToolVisible API Key 是否可见该工具（与服务端实际拦截口径一致）。
func mcpToolVisible(keyID, name string) bool {
	switch name {
	case aiassistantsvc.ToolDBQuery, aiassistantsvc.ToolNotifications:
		return false
	case aiassistantsvc.ToolAppLogs:
		return apikey.Authorize(keyID, `tasks`, `read`)
	case aiassistantsvc.ToolContainerLogs:
		return apikey.Authorize(keyID, `manager/container`, `read`)
	}
	return true
}

// callToolParams tools/call 入参。
type callToolParams struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

// callTool 执行一次工具调用；执行失败以 isError 结果返回（由客户端模型决定下一步）。
func (h *Handler) callTool(uid, keyID string, params json.RawMessage) (any, *rpcError) {
	req := &callToolParams{}
	if len(params) > 0 {
		if err := json.Unmarshal(params, req); err != nil {
			return nil, &rpcError{Code: errInvalid, Message: `params 解析失败：` + err.Error()}
		}
	}
	switch req.Name {
	case panelOverviewTool:
		if strings.Compare(keyID, ``) != 0 && !apikey.Authorize(keyID, `dashboard`, `read`) {
			return errorResult(`API Key 缺少 dashboard:read 权限，无法读取面板概览`), nil
		}
		return textResult(h.overviewText()), nil
	case panelAPITool:
		args, err := json.Marshal(req.Arguments)
		if err != nil {
			return nil, &rpcError{Code: errInvalid, Message: `arguments 序列化失败：` + err.Error()}
		}
		return h.callPanelAPI(uid, keyID, args)
	case aiassistantsvc.ToolDBQuery, aiassistantsvc.ToolAPIQuery,
		aiassistantsvc.ToolAppLogs, aiassistantsvc.ToolContainerLogs, aiassistantsvc.ToolNotifications:
		args, err := json.Marshal(req.Arguments)
		if err != nil {
			return nil, &rpcError{Code: errInvalid, Message: `arguments 序列化失败：` + err.Error()}
		}
		_, result, failed, execErr := h.svc.ExecuteToolCallScoped(uid, keyID, req.Name, string(args))
		if execErr != nil {
			return errorResult(execErr.Error()), nil
		}
		if failed {
			return errorResult(result), nil
		}
		return textResult(result), nil
	default:
		return nil, &rpcError{Code: errInvalid, Message: `未知工具：` + req.Name}
	}
}

// overviewText 面板概览转纯文本。
func (h *Handler) overviewText() string {
	view, err := h.svc.PanelContext()
	if err != nil {
		return `面板概览读取失败：` + err.Error()
	}
	lines := append([]string{view.Summary}, view.Lines...)
	return strings.Join(lines, "\n")
}

// textResult MCP 文本内容结果。
func textResult(text string) map[string]any {
	return map[string]any{
		`content`: []map[string]any{{`type`: `text`, `text`: text}},
	}
}

// errorResult MCP 错误结果（isError=true，内容为错误说明）。
func errorResult(message string) map[string]any {
	return map[string]any{
		`content`: []map[string]any{{`type`: `text`, `text`: message}},
		`isError`: true,
	}
}

// panelVersion 面板版本号（serverInfo 用）。
func panelVersion() string { return bootstrap.Version() }
