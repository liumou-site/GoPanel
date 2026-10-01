// Request.go 主机节点域的写操作请求体（入参）。
package hostnode

// CreateInput 新增主机节点入参。
type CreateInput struct {
	Name    string `json:"name"`    // 名称
	Address string `json:"address"` // 形如 http://10.0.0.2:12395
	Token   string `json:"token"`   // 节点令牌（必填；落库前加密）
	Remark  string `json:"remark"`  // 备注
}

// UpdateInput 编辑主机节点入参。
// Token 留空表示沿用原值（凭据字段只在请求时上行，不下发）。
type UpdateInput struct {
	Name    string `json:"name"`    // 名称
	Address string `json:"address"` // 形如 http://10.0.0.2:12395
	Token   string `json:"token"`   // 节点令牌（留空=不修改）
	Remark  string `json:"remark"`  // 备注
}
