package aiassistant

import (
	"encoding/json"
	"fmt"
	"strings"

	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
	"cnb.cool/liumou178/GoPanel/internal/service/apikey"
)

// 对话内可用的工具名（MCP 端额外提供 panel_overview，见 handler/mcp）。
const (
	ToolDBQuery       = `db_query`
	ToolAPIQuery      = `api_request`
	ToolAppLogs       = `app_logs`
	ToolContainerLogs = `container_logs`
	ToolNotifications = `notifications`
	maxToolArgLen     = 4000 // 工具参数展示截断
)

// toolResultMaxChars 回填给上游的工具结果字符上限。
const toolResultMaxChars = 16000

// ToolDefs 按权限开关组装声明给上游的工具清单（关闭的工具不声明，模型不可见）。
func (s *Service) ToolDefs() []aidata.UpstreamTool {
	dbEnabled, apiEnabled := s.ToolAvailability()
	logsEnabled, _ := s.viewAvailability()
	tools := make([]aidata.UpstreamTool, 0, 5)
	if dbEnabled {
		tools = append(tools, aidata.UpstreamTool{
			Type: `function`,
			Function: aidata.UpstreamToolMethod{
				Name:        ToolDBQuery,
				Description: `对 GoPanel 面板数据库执行只读 SQL 查询（仅 SELECT/WITH/EXPLAIN，自动补 LIMIT，最多返回 200 行）。表结构包含反向代理站点(reverse_proxy)、证书(certificate)、上游(upstream/upstream_node)、受管主机(host_node)、DNS 账号(dns_account)、任务(task_kv) 等。`,
				Parameters: map[string]any{
					`type`: `object`,
					`properties`: map[string]any{
						`sql`: map[string]any{
							`type`:        `string`,
							`description`: `只读 SQL，例如 SELECT name, domain, ssl_enabled FROM reverse_proxy LIMIT 20`,
						},
					},
					`required`: []string{`sql`},
				},
			},
		})
	}
	if apiEnabled {
		tools = append(tools, aidata.UpstreamTool{
			Type: `function`,
			Function: aidata.UpstreamToolMethod{
				Name:        ToolAPIQuery,
				Description: `调用 GoPanel 面板自身的 HTTP 接口读取数据（仅 GET；路径以 /api/ 开头，可带查询串；鉴权、文件内容、终端、备份、导出下载类接口被禁止）。返回接口的 HTTP 状态与 JSON 响应体。`,
				Parameters: map[string]any{
					`type`: `object`,
					`properties`: map[string]any{
						`path`: map[string]any{
							`type`:        `string`,
							`description`: `接口路径与查询串，例如 /proxy/list?page=1&size=20 或 /dashboard/summary`,
						},
					},
					`required`: []string{`path`},
				},
			},
		})
	}
	if logsEnabled {
		tools = append(tools, viewToolDecl(ToolAppLogs,
			`查看 GoPanel 后台任务与应用安装日志：task_id 留空返回最近任务摘要（含安装/升级状态、进度与失败原因）；传入 task_id 返回该任务的日志尾部。`,
			map[string]any{
				`task_id`: map[string]any{`type`: `string`, `description`: `任务 ID（留空列出最近任务）`},
				`tail`:    map[string]any{`type`: `integer`, `description`: `日志尾部行数，默认 100，最大 500`},
			}, nil))
		tools = append(tools, viewToolDecl(ToolContainerLogs,
			`查看容器运行日志（Docker logs 尾部）：container 填容器 ID 或名称。`,
			map[string]any{
				`container`: map[string]any{`type`: `string`, `description`: `容器 ID 或名称`},
				`tail`:      map[string]any{`type`: `integer`, `description`: `尾部行数，默认 100，最大 500`},
				`since`:     map[string]any{`type`: `string`, `description`: `起始时间：all / 24h / 4h / 1h / 10m 或 RFC3339（留空为最近）`},
			}, []string{`container`}))
		tools = append(tools, viewToolDecl(ToolNotifications,
			`查看站内通知（时间倒序）：版本发现、任务结果、错误告警等系统消息。`,
			map[string]any{
				`level`:       map[string]any{`type`: `string`, `description`: `级别筛选：info / warn / error（留空为全部）`},
				`unread_only`: map[string]any{`type`: `boolean`, `description`: `仅看未读`},
				`limit`:       map[string]any{`type`: `integer`, `description`: `条数，默认 20，最大 50`},
			}, nil))
	}
	return tools
}

// viewToolDecl 日志/通知类查看工具的声明（共用 logs_view_enabled 开关）。
func viewToolDecl(name, desc string, properties map[string]any, required []string) aidata.UpstreamTool {
	return aidata.UpstreamTool{
		Type: `function`,
		Function: aidata.UpstreamToolMethod{
			Name: name, Description: desc,
			Parameters: map[string]any{
				`type`: `object`, `properties`: properties, `required`: required,
			},
		},
	}
}

// ExecuteToolCall 执行一次工具调用，返回（给用户看的进度行, 回填给上游的 JSON 结果, 是否执行失败, 错误）。
// 工具失败不中断对话：failed=true 时 result 为错误 JSON，照样回填，由模型决定下一步。
// err 仅用于协议级异常（未知工具 / 参数解析失败）。
func (s *Service) ExecuteToolCall(uid, name, argsJSON string) (string, string, bool, error) {
	return s.ExecuteToolCallScoped(uid, ``, name, argsJSON)
}

// ExecuteToolCallScoped 在 API Key 场景下执行工具：先按 Key 业务权限过滤，
// 再把 Key 标识透传给 api_request 的内部调用，确保不能借 MCP 越权。
func (s *Service) ExecuteToolCallScoped(uid, keyID, name, argsJSON string) (string, string, bool, error) {
	if strings.Compare(keyID, ``) != 0 {
		if message, denied := apiKeyToolDenied(keyID, name); denied {
			return toolDisplay(name, ``), toolErrorJSON(fmt.Errorf(`%s`, message)), true, nil
		}
		if strings.EqualFold(name, ToolAPIQuery) {
			return s.execAPIQueryScoped(uid, keyID, argsJSON)
		}
	}
	switch name {
	case ToolDBQuery:
		return s.execDBQuery(argsJSON)
	case ToolAPIQuery:
		return s.execAPIQuery(uid, argsJSON)
	case ToolAppLogs:
		return execViewTool(aidata.AppLogsParams{}, name, argsJSON, func(params *aidata.AppLogsParams) (any, error) {
			return s.AppLogs(params.TaskID, params.Tail)
		})
	case ToolContainerLogs:
		return execViewTool(aidata.ContainerLogsParams{}, name, argsJSON, func(params *aidata.ContainerLogsParams) (any, error) {
			return s.ContainerLogs(params.Container, params.Tail, params.Since)
		})
	case ToolNotifications:
		return execViewTool(aidata.NotificationsParams{}, name, argsJSON, func(params *aidata.NotificationsParams) (any, error) {
			return s.Notifications(params.Level, params.UnreadOnly, params.Limit)
		})
	default:
		return ``, ``, false, fmt.Errorf(`未知工具：%s`, name)
	}
}

// apiKeyToolDenied 判断 API Key 是否被禁止调用该工具（面板管理类能力一律拒绝）。
func apiKeyToolDenied(keyID, name string) (string, bool) {
	switch name {
	case ToolDBQuery:
		return `API Key 不允许执行数据库查询`, true
	case ToolNotifications:
		return `API Key 不允许读取站内通知`, true
	case ToolAppLogs:
		if !apikey.Authorize(keyID, `tasks`, `read`) {
			return `API Key 缺少 tasks:read 权限，无法查看任务日志`, true
		}
	case ToolContainerLogs:
		if !apikey.Authorize(keyID, `manager/container`, `read`) {
			return `API Key 缺少 manager/container:read 权限，无法查看容器日志`, true
		}
	}
	return ``, false
}

// execViewTool 日志/通知类工具的通用执行：解析参数 → 调用 → JSON 化并按预算截断。
func execViewTool[P any](_ P, name, argsJSON string, run func(*P) (any, error)) (string, string, bool, error) {
	params := new(P)
	if strings.Compare(strings.TrimSpace(argsJSON), ``) != 0 {
		if err := json.Unmarshal([]byte(argsJSON), params); err != nil {
			return ``, ``, false, fmt.Errorf(`参数解析失败：%v`, err)
		}
	}
	display := toolDisplay(name, truncate(strings.TrimSpace(argsJSON), maxToolArgLen))
	result, err := run(params)
	if err != nil {
		return display, toolErrorJSON(err), true, nil
	}
	raw, merr := json.Marshal(result)
	if merr != nil {
		return display, toolErrorJSON(merr), true, nil
	}
	return display, truncate(string(raw), toolResultMaxChars), false, nil
}

// execDBQuery 解析参数并执行只读查询。
func (s *Service) execDBQuery(argsJSON string) (string, string, bool, error) {
	params := &aidata.DBQueryParams{}
	if err := json.Unmarshal([]byte(argsJSON), params); err != nil {
		return ``, ``, false, fmt.Errorf(`参数解析失败：%v`, err)
	}
	display := toolDisplay(ToolDBQuery, truncate(strings.Join(strings.Fields(params.SQL), ` `), maxToolArgLen))
	result, err := s.DBQuery(params.SQL)
	if err != nil {
		return display, toolErrorJSON(err), true, nil
	}
	raw, merr := json.Marshal(result)
	if merr != nil {
		return display, toolErrorJSON(merr), true, nil
	}
	return display, truncate(string(raw), toolResultMaxChars), false, nil
}

// execAPIQueryScoped 解析参数并携带 Key 标识调用面板接口。
func (s *Service) execAPIQueryScoped(uid, keyID, argsJSON string) (string, string, bool, error) {
	params := &aidata.APIInvokeParams{}
	if err := json.Unmarshal([]byte(argsJSON), params); err != nil {
		return ``, ``, false, fmt.Errorf(`参数解析失败：%v`, err)
	}
	display := toolDisplay(ToolAPIQuery, truncate(strings.TrimSpace(params.Path), maxToolArgLen))
	result, err := s.APIRequestScoped(uid, keyID, params.Path)
	if err != nil {
		return display, toolErrorJSON(err), true, nil
	}
	raw, merr := json.Marshal(result)
	if merr != nil {
		return display, toolErrorJSON(merr), true, nil
	}
	return display, truncate(string(raw), toolResultMaxChars), false, nil
}

// execAPIQuery 解析参数并调用面板接口。
func (s *Service) execAPIQuery(uid, argsJSON string) (string, string, bool, error) {
	params := &aidata.APIInvokeParams{}
	if err := json.Unmarshal([]byte(argsJSON), params); err != nil {
		return ``, ``, false, fmt.Errorf(`参数解析失败：%v`, err)
	}
	display := toolDisplay(ToolAPIQuery, truncate(strings.TrimSpace(params.Path), maxToolArgLen))
	result, err := s.APIRequest(uid, params.Path)
	if err != nil {
		return display, toolErrorJSON(err), true, nil
	}
	raw, merr := json.Marshal(result)
	if merr != nil {
		return display, toolErrorJSON(merr), true, nil
	}
	return display, truncate(string(raw), toolResultMaxChars), false, nil
}

// toolDisplay 工具执行进度行（SSE tool 事件文本）。
func toolDisplay(name, detail string) string {
	return fmt.Sprintf(`%s %s`, name, detail)
}

// toolErrorJSON 工具失败时回填给上游的错误信息（JSON 字符串）。
func toolErrorJSON(err error) string {
	raw, _ := json.Marshal(map[string]string{`error`: err.Error()})
	return string(raw)
}
