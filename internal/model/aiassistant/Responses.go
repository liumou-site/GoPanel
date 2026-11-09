package aiassistant

// ConfigView 单组配置的脱敏视图（绝不含 API Key 明文/密文）。
type ConfigView struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Provider  Provider `json:"provider"`
	BaseURL   string   `json:"base_url"`
	Model     string   `json:"model"`
	KeyMask   string   `json:"key_mask"`
	HasKey    bool     `json:"has_key"`
	UpdatedAt int64    `json:"updated_at"`
}

// ProviderInfo 前端渲染服务商下拉所需的元信息。
type ProviderInfo struct {
	ID        Provider `json:"id"`
	Name      string   `json:"name"`
	BaseURL   string   `json:"base_url"`
	ModelMode string   `json:"model_mode"`
}

// ConfigListView 配置列表响应。
type ConfigListView struct {
	List      []ConfigView   `json:"list"`
	ActiveID  string         `json:"active_id"`
	Providers []ProviderInfo `json:"providers"`
}

// ModelsView 模型清单响应：官方为清单 + select 模式，自定义为 manual 模式空清单。
type ModelsView struct {
	Models []string `json:"models"`
	Mode   string   `json:"mode"`
}

// TestResult 弹窗「测试连接」结果（错误已脱敏）。
type TestResult struct {
	OK             bool   `json:"ok"`
	LatencyMs      int64  `json:"latency_ms"`
	ModelCount     int    `json:"model_count"`
	ModelAvailable bool   `json:"model_available"`
	Message        string `json:"message"`
}

// PanelContextView 面板只读概览（字段白名单，不含任何凭据）。
type PanelContextView struct {
	Summary string   `json:"summary"`
	Lines   []string `json:"lines"`
}

// FileContextView 受控文件读取结果。
type FileContextView struct {
	Path      string `json:"path"`
	Content   string `json:"content"`
	Truncated bool   `json:"truncated"`
}

// CommandSuggestion AI 给出的命令建议，含服务端签发的审批凭证。
type CommandSuggestion struct {
	ApprovalID string `json:"approval_id"`
	Cmd        string `json:"cmd"`
	Cwd        string `json:"cwd"`
	Reason     string `json:"reason"`
	Risk       string `json:"risk"`
}

// ExecResult 命令受控执行结果。
type ExecResult struct {
	OK       bool   `json:"ok"`
	Output   string `json:"output"`
	ExitCode int    `json:"exit_code"`
	CostMs   int64  `json:"cost_ms"`
	Blocked  bool   `json:"blocked"`
	Message  string `json:"message"`
}

// Usage 上游返回的 token 用量（可选）。
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}
