// Responses.go 容器管理域的读操作响应体（出参）。
package docker

// LogsResult 容器日志响应。
type LogsResult struct {
	Logs string `json:"logs"` // 日志
}
