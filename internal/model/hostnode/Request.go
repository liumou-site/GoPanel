// Request.go 主机节点域的写操作请求体（入参）。
package hostnode

// CommandInput 签发注册命令入参。
//
// 主节点只签发注册令牌、不创建节点记录：令牌经注册命令下发到子节点执行，
// 由节点带令牌自报身份完成注册（见 RegisterInput）。
type CommandInput struct {
	Remark string `json:"remark"` // 备注（可选，便于区分多枚待用令牌）
}

// UpdateInput 编辑主机节点入参。
//
// 不含令牌：令牌的变更走「重置令牌」独立动作（ResetToken），
// 避免编辑表单误触导致全量节点失联。
type UpdateInput struct {
	Name    string `json:"name"`    // 名称
	Address string `json:"address"` // 形如 http://10.0.0.2:12395
	Remark  string `json:"remark"`  // 备注
}

// RegisterInput 节点自助注册入参（令牌经 X-Node-Token 头传递，不进请求体）。
//
// 身份信息全部由节点自报：主节点不预填任何内容，节点记录只能由节点
// 这次注册动作创建。
type RegisterInput struct {
	Hostname string `json:"hostname"` // 节点主机名（作为节点名，重名自动加序号）
	Address  string `json:"address"`  // 主节点访问本机面板的地址（节点自报，可空，之后可在主节点补录）
	Version  string `json:"version"`  // 节点面板版本
	OS       string `json:"os"`       // 节点操作系统
	Arch     string `json:"arch"`     // 节点架构
}
