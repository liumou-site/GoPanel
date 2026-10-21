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
	Uuid     string `json:"uuid"`     // 本机节点 UUID（审批通过后回填，未接入为空）
	Hostname string `json:"hostname"` // 节点主机名
	Version  string `json:"version"`  // agent 版本号
	OS       string `json:"os"`       // 节点操作系统
	Arch     string `json:"arch"`     // 节点系统架构
	Protocol string `json:"protocol"` // agent 协议版本
}

// SelfView 本机接入状态视图，供面板「本机接入」面板展示。
//
// 只回报「是否已拿到 API Key」与申请状态，Key 明文永不出节点。
type SelfView struct {
	Configured  bool   `json:"configured"`   // 是否已领取节点专属 API Key
	Master      string `json:"master"`       // 已配置的主节点访问地址（未配置为空）
	NodeUuid    string `json:"node_uuid"`    // 本机节点 UUID（审批通过后由主节点下发）
	ApplyUuid   string `json:"apply_uuid"`   // 最近一次接入申请 ID
	ApplyStatus string `json:"apply_status"` // 申请状态：pending / approved / rejected
	Hostname    string `json:"hostname"`     // 本机主机名
	Version     string `json:"version"`      // 本机 agent 版本
	OS          string `json:"os"`           // 本机操作系统
	Arch        string `json:"arch"`         // 本机系统架构
	Protocol    string `json:"protocol"`     // agent 协议版本
}

// ApplyReport 接入申请自报的身份（POST /api/agent/apply 请求体）。
//
// RequestId / Secret 由子节点本机生成：前者做幂等（重复提交同一张申请），
// 后者证明「这张申请是我提的」（轮询审批结果时必须带同一枚）。
type ApplyReport struct {
	RequestId string `json:"request_id"` // 幂等键
	Secret    string `json:"secret"`     // 申请凭据（明文，仅在本机与主节点之间传递）
	Hostname  string `json:"hostname"`   // 节点主机名
	Address   string `json:"address"`    // 主节点访问本机面板的地址（可空）
	Version   string `json:"version"`    // 本机面板版本
	OS        string `json:"os"`         // 本机操作系统
	Arch      string `json:"arch"`       // 本机系统架构
}

// ApplyResult 主节点受理申请后的返回。
type ApplyResult struct {
	Uuid   string `json:"uuid"`   // 申请 ID
	Status string `json:"status"` // pending / approved / rejected
}

// ApplyState 审批结果轮询返回。
//
// ApiKey 仅在审批通过后的首次领取时非空；已领取过的重复轮询返回空串，
// 子节点应以本地已保存的 Key 为准。
type ApplyState struct {
	Uuid     string `json:"uuid"`      // 申请 ID
	Status   string `json:"status"`    // pending / approved / rejected
	NodeUuid string `json:"node_uuid"` // 节点 UUID（与 API Key 绑定）
	Name     string `json:"name"`      // 主节点分配的节点名
	ApiKey   string `json:"api_key"`   // 专属 API Key 明文（仅首次领取）
	Remark   string `json:"remark"`    // 备注（拒绝原因等）
}

// JoinResult 保存接入信息并提交申请后的结果（PUT /api/nodeagent/self 响应）。
//
// 地址落库与「向主节点提交申请」是两步：主节点暂不可达时前者仍成功，
// Applied=false 并带 Warning，用户可稍后点「重新申请」（语义幂等）。
type JoinResult struct {
	Applied   bool   `json:"applied"`    // 是否已成功提交接入申请
	Status    string `json:"status"`     // 申请状态（pending / approved / rejected）
	ApplyUuid string `json:"apply_uuid"` // 申请 ID（轮询用）
	NodeUuid  string `json:"node_uuid"`  // 节点 UUID（审批通过后）
	Warning   string `json:"warning"`    // 提交失败说明（已保存地址，可重试）
}

// ConfigResult 配置推送落盘结果。
type ConfigResult struct {
	Path string `json:"path"` // 落盘绝对路径
	Size int    `json:"size"` // 写入字节数
}
