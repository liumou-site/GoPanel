// Request.go 主机节点域的写操作请求体（入参）。
package hostnode

// UpdateInput 编辑主机节点入参。
//
// 不含凭据：API Key 不可手动修改/重置，只能通过删除节点（同步失效）后
// 由子节点重新申请接入来更换，避免误操作让线上节点集体失联。
type UpdateInput struct {
	Name    string `json:"name"`    // 名称
	Address string `json:"address"` // 形如 http://10.0.0.2:12395
	Remark  string `json:"remark"`  // 备注
}

// ApplyInput 节点接入申请入参（POST /api/agent/apply）。
//
// 此时节点还没有任何凭据：RequestId + Secret 由子节点本机生成，Secret 的
// sha256 落库；后续轮询审批结果必须带上同一枚 Secret，防止别的机器来领
// 本该属于你的 API Key。
type ApplyInput struct {
	RequestId string `json:"request_id" binding:"required"` // 子节点生成的幂等键
	Secret    string `json:"secret" binding:"required"`     // 子节点生成的申请凭据（明文只在本机与主节点内存中转）
	Hostname  string `json:"hostname"`                      // 节点主机名（作为节点名，重名自动加序号）
	Address   string `json:"address"`                       // 主节点访问本机面板的地址（自报，可空）
	Version   string `json:"version"`                       // 节点面板版本
	OS        string `json:"os"`                            // 节点操作系统
	Arch      string `json:"arch"`                          // 节点架构
}

// RejectInput 拒绝接入申请入参。
type RejectInput struct {
	Remark string `json:"remark"` // 拒绝原因（回传给申请方展示）
}
