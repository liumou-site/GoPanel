// Package settings 系统设置域的领域结构体。
//
// 配置按「组」存储于框架 KV（gopanel_kv），本包目前实现「自定义 DNS」组
// （key `system.dns`，与跨域 system.cors / 自动续签 system.ssl_renew 同一机制）。
package settings

// DnsSettings 自定义 DNS 配置（保存于 KV `system.dns`）。
type DnsSettings struct {
	// Enabled 是否启用自定义 DNS
	Enabled bool `json:"enabled"` // 启用
	// Servers DNS 服务器地址列表（仅 IPv4，去重后保留顺序）
	Servers []string `json:"servers"` // DNS服务器列表
	// UpdatedAt 最近一次修改时间（Unix 秒）
	UpdatedAt int64 `json:"updated_at"` // 更新时间
}

// SaveRequest 保存自定义 DNS 的请求体（管理后台「系统设置 → 自定义 DNS」页提交）。
type SaveRequest struct {
	// Enabled 是否启用自定义 DNS
	Enabled bool `json:"enabled"` // 启用
	// Servers DNS 服务器地址列表（仅 IPv4）
	Servers []string `json:"servers"` // DNS服务器列表
}

// StateResponse 自定义 DNS 状态视图（GET /manager/settings/dns 返回）。
type StateResponse struct {
	// Settings 已保存的配置
	Settings DnsSettings `json:"settings"`
	// Applied 当前 resolv.conf 是否已应用该配置（启用且文件内自定义块与配置一致）
	Applied bool `json:"applied"` // 是否已应用
	// CurrentNameservers 当前 resolv.conf 中生效的 nameserver（宿主视角）
	CurrentNameservers []string `json:"current_nameservers"` // 当前生效的DNS
	// Path 目标 resolv.conf 实际路径（宿主机视角）
	Path string `json:"path"` // 路径
	// Warnings 环境提示（如 resolv.conf 为 systemd-resolved 管理的符号链接）
	Warnings []string `json:"warnings"` // 警告列表
}

// TestRequest 连通性检测请求体（POST /manager/settings/dns/test）。
type TestRequest struct {
	// Servers 待检测的 DNS 服务器地址列表（IPv4，最多 5 个）
	Servers []string `json:"servers"` // DNS服务器列表
	// Domain 检测解析的目标域名，留空默认 www.baidu.com
	Domain string `json:"domain"` // 检测域名
}

// TestResult 单个 DNS 服务器的检测结果。
type TestResult struct {
	// Server 被检测的服务器地址
	Server string `json:"server"` // 服务名
	// OK 是否连通（成功解析出至少一个 A 记录）
	OK bool `json:"ok"` // 是否正常
	// LatencyMs 查询耗时（毫秒）
	LatencyMs int64 `json:"latency_ms"` // 延迟（毫秒）
	// Answers 解析出的 IP 地址列表（失败时为空）
	Answers []string `json:"answers"` // 解析结果
	// Error 失败原因（失败时非空）
	Error string `json:"error,omitempty"` // 错误信息
}

// TestResponse 连通性检测结果视图。
type TestResponse struct {
	// Domain 实际使用的检测域名
	Domain string `json:"domain"` // 检测域名
	// Results 各服务器检测结果（按请求顺序）
	Results []TestResult `json:"results"` // 检测结果列表
}
