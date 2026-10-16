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

// RegisterReport 节点向主节点自报的身份（POST /api/agent/register 请求体）。
//
// 令牌走 X-Node-Token 头（与 agent 协议一致），不进请求体；
// 主节点据此创建节点记录——「谁被管」只能由节点这次自报产生。
type RegisterReport struct {
	Hostname string `json:"hostname"` // 节点主机名（主节点用作节点名，重名自动加序号）
	Address  string `json:"address"`  // 主节点访问本机面板的地址（自报，可空，之后可在主节点补录）
	Version  string `json:"version"`  // 本机面板版本
	OS       string `json:"os"`       // 本机操作系统
	Arch     string `json:"arch"`     // 本机系统架构
}

// RegisterResult 主节点返回的注册结果（节点侧只用于展示与日志）。
type RegisterResult struct {
	Uuid string `json:"uuid"` // 注册成功创建（或刷新）的节点 UUID
	Name string `json:"name"` // 最终生效的节点名
}

// JoinResult 保存接入信息后的注册结果（PUT /api/nodeagent/self 响应）。
//
// 接入信息落库与「向主节点注册」是两步：前者写本机 KV，后者调主节点
// register 接口。主节点暂不可达时前者仍成功，Registered=false 并带
// Warning，用户可稍后重试（重新保存一次即可，语义幂等）。
type JoinResult struct {
	Registered bool   `json:"registered"` // 是否已在主节点完成注册
	NodeUuid   string `json:"node_uuid"`  // 主节点分配的节点 UUID（未注册为空）
	Warning    string `json:"warning"`    // 注册失败说明（已保存接入信息，可重试）
}
