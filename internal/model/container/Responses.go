// Responses.go 容器管理域的读操作响应体（出参）。
package container

// LogsResult 容器日志响应（REST 一次性拉取）。
type LogsResult struct {
	Logs string `json:"logs"` // 日志
	// Truncated 是否因累计字节上限被截断（true 时内容不含最早部分）
	Truncated bool `json:"truncated"`
}

// ComposeLogsView 编排项目日志聚合响应（REST 一次性拉取）。
type ComposeLogsView struct {
	Logs string `json:"logs"` // 聚合后的日志文本（多容器时每行带 [容器名] 前缀）
	// Truncated 是否因累计字节上限被截断（true 时内容不含最早部分）
	Truncated bool `json:"truncated"`
}
