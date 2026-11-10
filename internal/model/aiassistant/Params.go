package aiassistant

// 上游 OpenAI 兼容协议的请求/响应结构：只声明本域实际使用的字段，
// 不同厂商的额外字段一律忽略，错误体做宽松容错。

// UpstreamModelsResponse GET /models 响应。
type UpstreamModelsResponse struct {
	Data []UpstreamModel `json:"data"`
}

// UpstreamModel 单个模型条目。
type UpstreamModel struct {
	ID string `json:"id"`
}

// UpstreamMessage 发往上游的消息。
// Content 使用 any 以兼容三种形态：文本（string）、tool 消息的 JSON 结果（string）、
// 带 tool_calls 的 assistant 消息（null）。
type UpstreamMessage struct {
	Role       string             `json:"role"`
	Content    any                `json:"content"`
	ToolCalls  []UpstreamToolCall `json:"tool_calls,omitempty"`
	ToolCallID string             `json:"tool_call_id,omitempty"`
}

// UpstreamTool 声明给上游的 function 工具。
type UpstreamTool struct {
	Type     string             `json:"type"`
	Function UpstreamToolMethod `json:"function"`
}

// UpstreamToolMethod 工具的方法名、描述与 JSON Schema 参数。
type UpstreamToolMethod struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// UpstreamToolCall assistant 消息里回传的工具调用（完整形态）。
type UpstreamToolCall struct {
	ID       string             `json:"id"`
	Type     string             `json:"type"`
	Function UpstreamToolInvoke `json:"function"`
}

// UpstreamToolInvoke 工具调用明细：方法名与 JSON 字符串参数。
type UpstreamToolInvoke struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// UpstreamToolCallDelta 流式增量里的工具调用分片（按 Index 聚合）。
type UpstreamToolCallDelta struct {
	Index    int    `json:"index"`
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// UpstreamChatRequest POST /chat/completions 请求。
type UpstreamChatRequest struct {
	Model       string            `json:"model"`
	Messages    []UpstreamMessage `json:"messages"`
	Stream      bool              `json:"stream"`
	MaxTokens   int               `json:"max_tokens,omitempty"`
	Temperature float64           `json:"temperature,omitempty"`
	Tools       []UpstreamTool    `json:"tools,omitempty"`
}

// UpstreamChatChunk 流式响应中的单个 data 帧。
type UpstreamChatChunk struct {
	Choices []UpstreamChoice `json:"choices"`
	Usage   *Usage           `json:"usage,omitempty"`
	Error   *UpstreamErrBody `json:"error,omitempty"`
}

// UpstreamChoice 流式 choice。
type UpstreamChoice struct {
	Delta        UpstreamDelta `json:"delta"`
	FinishReason string        `json:"finish_reason"`
}

// UpstreamDelta 增量内容（可能为文本，也可能为工具调用分片）。
type UpstreamDelta struct {
	Content   string                  `json:"content"`
	ToolCalls []UpstreamToolCallDelta `json:"tool_calls,omitempty"`
}

// UpstreamErrBody 上游错误体（不同中转可能只有 message 字段）。
type UpstreamErrBody struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    string `json:"code"`
}

// StreamEvent 面板自有 SSE 事件（前端只认这一套格式）。
// Type 取值：delta / tool / commands / exec / done / error。
type StreamEvent struct {
	Type       string              `json:"type"`
	Text       string              `json:"text,omitempty"`
	Tool       string              `json:"tool,omitempty"` // tool 事件：正在执行的工具名
	Commands   []CommandSuggestion `json:"commands,omitempty"`
	ApprovalID string              `json:"approval_id,omitempty"` // exec 事件：对应的命令审批凭证
	Cmd        string              `json:"cmd,omitempty"`         // exec 事件：命令原文
	Result     *ExecResult         `json:"result,omitempty"`      // exec 事件：直控执行结果
	Usage      *Usage              `json:"usage,omitempty"`
	Message    string              `json:"message,omitempty"`
}
