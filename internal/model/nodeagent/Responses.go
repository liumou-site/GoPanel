// Responses.go nodeagent 域的响应体（出参）。
package nodeagent

// StatusView /api/agent/status 响应：节点运行信息。
// 字段名与主节点探测解析结构（service/hostnode 的 agentStatusResponse）严格对齐。
type StatusView struct {
	Version string `json:"version"` // agent 版本号
	OS      string `json:"os"`      // 节点操作系统
	Arch    string `json:"arch"`    // 节点系统架构
}

// HelloView /api/agent/hello 响应：握手，附带节点身份。
type HelloView struct {
	Hostname string `json:"hostname"` // 节点主机名
	Version  string `json:"version"`  // agent 版本号
	OS       string `json:"os"`       // 节点操作系统
	Arch     string `json:"arch"`     // 节点系统架构
	Protocol string `json:"protocol"` // agent 协议版本
}

// SelfView 本机接入状态视图，供面板「本机接入」面板展示。
//
// 只回报「是否已配置令牌」与主节点地址，令牌明文永不出节点。
type SelfView struct {
	Configured bool   `json:"configured"` // 是否已保存接入令牌
	Master     string `json:"master"`     // 已接入的主节点访问地址（未接入为空）
	Hostname   string `json:"hostname"`   // 本机主机名
	Version    string `json:"version"`    // 本机 agent 版本
	OS         string `json:"os"`         // 本机操作系统
	Arch       string `json:"arch"`       // 本机系统架构
	Protocol   string `json:"protocol"`   // agent 协议版本
}

// ConfigResult 配置推送落盘结果。
type ConfigResult struct {
	Path string `json:"path"` // 落盘绝对路径
	Size int    `json:"size"` // 写入字节数
}
