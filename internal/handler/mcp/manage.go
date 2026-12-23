package mcp

import (
	"encoding/json"
	"strings"

	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
	aiassistantsvc "cnb.cool/liumou178/GoPanel/internal/service/aiassistant"
)

// panelAPITool MCP 管理接口工具名（与 AI 数据工具共用权限开关，但独立开关控制）。
const panelAPITool = aiassistantsvc.ToolPanelAPI

// panelAPIToolDef 返回 MCP 管理接口工具声明。
func panelAPIToolDef() mcpTool {
	return mcpTool{
		Name: panelAPITool,
		Description: `管理调用 GoPanel 面板业务接口（支持 GET/POST/PUT/DELETE/PATCH）。` +
			`可用于容器与编排、应用商店安装/升级/卸载、反向代理站点、上游、证书、DNS 账号、防火墙/端口/路由/WAF/病毒扫描、` +
			`计划任务、任务中心、数据库管理等业务域；写操作可能创建后台任务，返回 task_id 后可用 GET /api/tasks/{id} 查询进度。` +
			`受「MCP 管理」总开关与 API Key 业务权限双重限制（需 mcp:write 及目标资源 write 权限）；` +
			`文件管理、系统设置、API Key、用户/RBAC、备份、节点接入、终端/桌面、导出/下载、私钥与 exec 类接口始终禁止。`,
		InputSchema: map[string]any{
			`type`: `object`,
			`properties`: map[string]any{
				`method`: map[string]any{
					`type`:        `string`,
					`enum`:        []string{`GET`, `POST`, `PUT`, `DELETE`, `PATCH`},
					`description`: `HTTP 方法；列表/详情用 GET，创建/执行/更新用 POST/PUT，删除用 DELETE`,
				},
				`path`: map[string]any{
					`type`: `string`,
					`description`: `以 /api/ 开头的面板接口路径（可带查询串），例如 GET /api/store/installed、` +
						`POST /api/store/apps/{id}/apply、POST /api/manager/container/container_action`,
				},
				`body`: map[string]any{
					`type`:        `object`,
					`description`: `可选 JSON 请求体（POST/PUT/PATCH/DELETE 使用），最大 128KB`,
				},
			},
			`required`: []string{`method`, `path`},
		},
	}
}

// panelAPICallParams panel_api 工具入参。
type panelAPICallParams struct {
	Method string          `json:"method"`
	Path   string          `json:"path"`
	Body   json.RawMessage `json:"body"`
}

// callPanelAPI 执行 panel_api 工具调用。
func (h *Handler) callPanelAPI(uid, keyID string, params json.RawMessage) (any, *rpcError) {
	req := &panelAPICallParams{}
	if len(params) > 0 {
		if err := json.Unmarshal(params, req); err != nil {
			return nil, &rpcError{Code: errInvalid, Message: `params 解析失败：` + err.Error()}
		}
	}
	if strings.Compare(strings.TrimSpace(req.Method), ``) == 0 || strings.Compare(strings.TrimSpace(req.Path), ``) == 0 {
		return errorResult(`panel_api 需要 method 与 path 参数`), nil
	}
	var body json.RawMessage
	if len(req.Body) > 0 && strings.Compare(strings.TrimSpace(string(req.Body)), `null`) != 0 {
		body = req.Body
	}
	result, err := h.svc.PanelAPIRequestScoped(uid, keyID, &aidata.PanelAPIRequest{
		Method: req.Method, Path: req.Path, Body: body,
	})
	if err != nil {
		return errorResult(err.Error()), nil
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return errorResult(`序列化接口响应失败：` + err.Error()), nil
	}
	if result.Status >= 400 {
		return errorResult(string(raw)), nil
	}
	return textResult(string(raw)), nil
}
