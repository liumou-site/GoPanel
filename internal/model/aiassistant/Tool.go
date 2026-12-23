package aiassistant

import "encoding/json"

// Tool.go AI 数据工具域的模型：权限开关、工具入参/出参、上游协议扩展。

// KV 存储坐标：工具权限开关（与配置同域不同键，不新增迁移表）。
const (
	ToolKVType = `aiassistant`
	ToolKVKey  = `tools`
)

// ToolSettings AI 数据工具权限开关（默认全关：只有管理员显式打开，AI 才能查库/调接口）。
type ToolSettings struct {
	// DBQueryEnabled 允许 AI 执行只读 SQL 查询面板数据库。
	DBQueryEnabled bool `json:"db_query_enabled"`
	// APIQueryEnabled 允许 AI 调用面板 HTTP 接口（仅 GET 读取类）。
	APIQueryEnabled bool `json:"api_query_enabled"`
	// LogsViewEnabled 允许 AI 查看任务/应用安装日志、容器运行日志与站内通知。
	LogsViewEnabled bool `json:"logs_view_enabled"`
	// DirectActionEnabled 允许 AI 直接执行其给出的命令（跳过逐条审批；
	// 危险命令守卫、超时与审计照常生效）。
	DirectActionEnabled bool `json:"direct_action_enabled"`
	// MCPManageEnabled 允许通过 MCP 调用面板业务管理接口（写操作）；
	// 仍需 API Key 具备 mcp:write 与目标业务资源的 write 权限。
	MCPManageEnabled bool `json:"mcp_manage_enabled"`
}

// Clone 深拷贝（值类型，直接拷贝即可）。
func (t ToolSettings) Clone() ToolSettings { return t }

// ToolSettingsView 工具权限视图（接口层返回）。
type ToolSettingsView struct {
	DBQueryEnabled      bool   `json:"db_query_enabled"`
	APIQueryEnabled     bool   `json:"api_query_enabled"`
	LogsViewEnabled     bool   `json:"logs_view_enabled"`
	DirectActionEnabled bool   `json:"direct_action_enabled"`
	MCPManageEnabled    bool   `json:"mcp_manage_enabled"`
	MCPEndpoint         string `json:"mcp_endpoint"` // MCP 接入地址（供外部 AI 工具配置）
}

// SaveToolSettingsRequest 更新工具权限开关的请求。
type SaveToolSettingsRequest struct {
	DBQueryEnabled      *bool `json:"db_query_enabled"`
	APIQueryEnabled     *bool `json:"api_query_enabled"`
	LogsViewEnabled     *bool `json:"logs_view_enabled"`
	DirectActionEnabled *bool `json:"direct_action_enabled"`
	MCPManageEnabled    *bool `json:"mcp_manage_enabled"`
}

// 日志与通知查看工具的入参。
type (
	// AppLogsParams app_logs 工具入参：task_id 留空列出最近任务，填写返回该任务日志尾部。
	AppLogsParams struct {
		TaskID string `json:"task_id"`
		Tail   int    `json:"tail"`
	}
	// ContainerLogsParams container_logs 工具入参。
	ContainerLogsParams struct {
		Container string `json:"container"`
		Tail      int    `json:"tail"`
		Since     string `json:"since"`
	}
	// NotificationsParams notifications 工具入参。
	NotificationsParams struct {
		Level      string `json:"level"`
		UnreadOnly bool   `json:"unread_only"`
		Limit      int    `json:"limit"`
	}
)

// DBQueryParams db_query 工具入参。
type DBQueryParams struct {
	SQL string `json:"sql"`
}

// DBQueryResult 只读 SQL 查询结果（行数/字节双上限，超出标记截断）。
type DBQueryResult struct {
	Columns   []string `json:"columns"`
	Rows      [][]any  `json:"rows"`
	RowCount  int      `json:"row_count"`
	Truncated bool     `json:"truncated"`
	ElapsedMs int64    `json:"elapsed_ms"`
}

// APIInvokeParams api_request 工具入参（path 可含查询串，如 /proxy/list?page=1&size=20）。
type APIInvokeParams struct {
	Path string `json:"path"`
}

// APIInvokeResult 面板接口调用结果（响应体截断至上限）。
type APIInvokeResult struct {
	Status    int    `json:"status"`
	Body      string `json:"body"`
	Truncated bool   `json:"truncated"`
	ElapsedMs int64  `json:"elapsed_ms"`
}

// PanelAPIRequest MCP 管理接口调用参数（method/path/可选 JSON body）。
type PanelAPIRequest struct {
	Method string          `json:"method"`
	Path   string          `json:"path"`
	Body   json.RawMessage `json:"body,omitempty"`
}
