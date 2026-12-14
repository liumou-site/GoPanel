// responses.go API Key 域响应模型（域无独立 model 包，类型随服务包就近定义）。
package apikey

// StateResponse API Key 总览响应（GET /manager/apikey）。
type StateResponse struct {
	Enabled  bool          `json:"enabled"`   // 总开关是否开启
	Keys     []Key         `json:"keys"`      // Key 列表（脱敏）
	Catalog  []ScopeOption `json:"catalog"`   // 权限目录
	ClientIP string        `json:"client_ip"` // 当前客户端 IP
}

// EnabledResponse 总开关更新响应。
type EnabledResponse struct {
	Enabled bool `json:"enabled"` // 更新后的开关状态
}
