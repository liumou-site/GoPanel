// Request.go 主机节点域的写操作请求体（入参）。
package hostnode

// CreateInput 新增主机节点入参。
//
// 节点接入令牌不由调用方指定：主节点生成后随 CreateResult 一次性下发，
// 用户在子节点「本机接入」处粘贴（语义见 model.go 顶部说明）。
type CreateInput struct {
	Name    string `json:"name"`    // 名称
	Address string `json:"address"` // 形如 http://10.0.0.2:12395
	Remark  string `json:"remark"`  // 备注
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
