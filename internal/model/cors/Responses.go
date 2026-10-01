// Responses.go CORS 域的读操作响应体（出参）。
package cors

// StateResponse 跨域设置查询响应（生效配置 + 默认值 + 来源）。
type StateResponse struct {
	Effective Config `json:"effective"` // 生效配置
	Defaults  Config `json:"defaults"`  // 默认配置
	Source    string `json:"source"`    // 来源
}
