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
type UpstreamMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// UpstreamChatRequest POST /chat/completions 请求。
type UpstreamChatRequest struct {
	Model       string            `json:"model"`
	Messages    []UpstreamMessage `json:"messages"`
	Stream      bool              `json:"stream"`
	MaxTokens   int               `json:"max_tokens,omitempty"`
	Temperature float64           `json:"temperature,omitempty"`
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

// UpstreamDelta 增量内容。
type UpstreamDelta struct {
	Content string `json:"content"`
}

// UpstreamErrBody 上游错误体（不同中转可能只有 message 字段）。
type UpstreamErrBody struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    string `json:"code"`
}

// StreamEvent 面板自有 SSE 事件（前端只认这一套格式）。
// Type 取值：delta / commands / done / error。
type StreamEvent struct {
	Type     string              `json:"type"`
	Text     string              `json:"text,omitempty"`
	Commands []CommandSuggestion `json:"commands,omitempty"`
	Usage    *Usage              `json:"usage,omitempty"`
	Message  string              `json:"message,omitempty"`
}
