// proxy.go 代理地址设置（系统设置「代理地址」组）的领域结构体。
//
// 配置持久化于框架 KV（`system.http_proxy`）：面板对外请求（升级检查/下载、
// 应用商店、AI 对话/平台、Docker registry 探测、SSL 证书签发等）经
// internal/pkg/httpx 统一走该代理；子节点通信与内网服务保持直连。
// KV 未配置时 httpx 回退环境变量 GOPANEL_HTTP_PROXY。
package settings

// ProxySettings 代理地址配置（保存于 KV `system.http_proxy`）。
type ProxySettings struct {
	// Enabled 是否启用代理（关闭时面板按直连 / 环境变量行为出站；
	// Address 保留不清空，便于重新启用）
	Enabled bool `json:"enabled"`
	// Address 代理地址：http:// / https:// / socks5://（可带 user:pass@），
	// 如 http://127.0.0.1:7890、socks5://127.0.0.1:7890；缺协议自动补 http://
	Address string `json:"address"`
	// UpdatedAt 最近一次修改时间（Unix 秒，0=从未保存）
	UpdatedAt int64 `json:"updated_at"`
}

// SaveProxyRequest 保存代理设置的请求体（POST /manager/settings/proxy）。
type SaveProxyRequest struct {
	// Enabled 是否启用代理
	Enabled bool `json:"enabled"`
	// Address 代理地址（启用时必填；关闭时保留原值不清空）
	Address string `json:"address"`
}

// ProxyTestRequest 代理连通性测试的请求体（POST /manager/settings/proxy/test）。
type ProxyTestRequest struct {
	// Address 待测代理地址；留空则测已保存且启用的配置
	Address string `json:"address"`
	// Target 测试目标 URL；留空用默认（https://www.gstatic.com/generate_204）
	Target string `json:"target"`
}

// ProxyTestResult 代理连通性测试结果（测不通不是接口错误，由 Success 区分）。
type ProxyTestResult struct {
	// Success 是否成功（目标返回 <400 的状态码）
	Success bool `json:"success"`
	// Proxy 实测使用的代理地址（调用方未指定时为生效配置）
	Proxy string `json:"proxy"`
	// Target 实际请求的目标 URL（空缺省时为后端默认值）
	Target string `json:"target"`
	// Status 目标返回的 HTTP 状态码（请求都没发出时为 0）
	Status int `json:"status"`
	// LatencyMs 从发起请求到收到响应的总耗时（毫秒）
	LatencyMs int64 `json:"latency_ms"`
	// Error 失败原因（成功为空）
	Error string `json:"error,omitempty"`
}
