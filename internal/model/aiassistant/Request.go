package aiassistant

// SaveConfigRequest 新增/编辑一组服务商配置。
// ID 为空表示新增；APIKey 留空表示沿用已保存的密钥。
type SaveConfigRequest struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Provider Provider `json:"provider"`
	BaseURL  string   `json:"base_url"`
	Model    string   `json:"model"`
	APIKey   string   `json:"api_key"`
}

// AiDraft 弹窗中的未保存草稿，供模型列表拉取与测试连接使用。
// ConfigID 非空时，APIKey 留空会沿用该配置已保存的密文。
type AiDraft struct {
	ConfigID string   `json:"config_id"`
	Provider Provider `json:"provider"`
	BaseURL  string   `json:"base_url"`
	Model    string   `json:"model"`
	APIKey   string   `json:"api_key"`
}

// ChatMessage 一条对话消息（OpenAI 兼容 role/content）。
type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ContextItem 用户手动附加的分析上下文。
// Kind 取值：panel（面板概览）/ file（受限文件）/ terminal（终端输出）。
type ContextItem struct {
	Kind    string `json:"kind"`
	Label   string `json:"label"`
	Content string `json:"content"`
}

// ChatRequest 流式对话请求。
type ChatRequest struct {
	ConfigID string        `json:"config_id"`
	Messages []ChatMessage `json:"messages"`
	Contexts []ContextItem `json:"contexts"`
	// AutoContext 是否自动附带面板只读概览（资源统计、异常明细、站点清单）。
	// nil 视为开启：前端默认打开并允许用户关闭；内容只有统计与配置摘要，绝不含凭据。
	AutoContext *bool `json:"auto_context"`
}

// AutoContextEnabled 是否自动附带面板概览（未显式传参时默认开启）。
func (r *ChatRequest) AutoContextEnabled() bool {
	if r == nil || r.AutoContext == nil {
		return true
	}
	return *r.AutoContext
}

// FileContextRequest 受控读取服务器日志/配置文件。
type FileContextRequest struct {
	Path  string `json:"path"`
	Lines int    `json:"lines"`
}

// ExecuteCommandRequest 命令审批通过后的执行请求。
// ApprovalID 由后端在流式回答结束时签发，短 TTL 且一次性。
type ExecuteCommandRequest struct {
	ApprovalID string `json:"approval_id"`
	Cmd        string `json:"cmd"`
	Cwd        string `json:"cwd"`
	Timeout    int    `json:"timeout"`
}
