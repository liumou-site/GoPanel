// Request.go 上游域的写操作请求体（入参）。
//
// 新增/编辑走 Input（携带节点数组），不直接暴露落库实体。
package upstream

// SaveInput 上游新增/编辑入参（节点数组随上游一并提交）。
type SaveInput struct {
	Name        string `json:"name"`         // 上游组名称
	Protocol    string `json:"protocol"`     // 后端协议（http/https/grpc/tcp）
	Weight      int    `json:"weight"`       // 默认权重
	MaxFails    int    `json:"max_fails"`    // 最大失败次数
	FailTimeout int    `json:"fail_timeout"` // 失败超时时间（秒）
	HealthCheck string `json:"health_check"` // 是否启用健康检查（on/off）
	HealthPath  string `json:"health_path"`  // 健康检查路径
	Status      string `json:"status"`       // 状态（enabled/disabled）
	Remark      string `json:"remark"`       // 备注
	AppIdent    string `json:"app_ident"`    // 来源应用标识（商店应用端口自动创建时写入；空=手工创建）
	Nodes       []Node `json:"nodes"`        // 后端节点列表
}

// ToUpstream 转换为落库实体（实体的默认值规范化在 service 侧调用）。
func (in *SaveInput) ToUpstream() *Upstream {
	return &Upstream{
		Name: in.Name, Protocol: in.Protocol, Weight: in.Weight,
		MaxFails: in.MaxFails, FailTimeout: in.FailTimeout,
		HealthCheck: in.HealthCheck, HealthPath: in.HealthPath,
		Status: in.Status, Remark: in.Remark, AppIdent: in.AppIdent,
	}
}
