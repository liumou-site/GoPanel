// Request.go 上游域的写操作请求体（入参）。
//
// 新增/编辑走 Input（携带节点绑定数组），不直接暴露落库实体。
package upstream

import "cnb.cool/liumou178/GoPanel/internal/model/enum"

// NodeBindInput 上游提交的节点绑定项。
// 后端节点是全局基础资源，上游只提交「引用哪个节点 + 该绑定的权重/备用」，
// 不再内联节点地址/端口（节点明细在节点资源上维护）。
type NodeBindInput struct {
	NodeUuid string `json:"node_uuid"` // 节点资源UUID
	Weight   int    `json:"weight"`    // 权重（0 落库时取默认 1）
	Backup   string `json:"backup"`    // 是否备用节点（on/off）
}

// SaveInput 上游新增/编辑入参（节点绑定数组随上游一并提交）。
// 上游只组合后端节点，不承载 HTTP/HTTPS 等节点协议。
type SaveInput struct {
	Name        string           `json:"name"`         // 上游组名称
	LoadBalance enum.LoadBalance `json:"load_balance"` // 负载均衡策略（round_robin/ip_hash/least_conn/random）
	Weight      int              `json:"weight"`       // 默认权重（新建绑定的初始权重）
	MaxFails    int              `json:"max_fails"`    // 最大失败次数
	FailTimeout int              `json:"fail_timeout"` // 失败超时时间（秒）
	HealthCheck enum.Switch      `json:"health_check"` // 是否启用健康检查
	HealthPath  string           `json:"health_path"`  // 健康检查路径
	Status      enum.Status      `json:"status"`       // 状态
	Remark      string           `json:"remark"`       // 备注
	AppIdent    string           `json:"app_ident"`    // 来源应用标识（商店应用端口自动创建时写入；空=手工创建）
	Bindings    []NodeBindInput  `json:"bindings"`     // 绑定的后端节点（权重/备用在绑定上配置）
}

// ToUpstream 转换为落库实体（实体的默认值规范化在 service 侧调用）。
func (in *SaveInput) ToUpstream() *Upstream {
	return &Upstream{
		Name: in.Name, LoadBalance: in.LoadBalance, Weight: in.Weight,
		MaxFails: in.MaxFails, FailTimeout: in.FailTimeout,
		HealthCheck: in.HealthCheck, HealthPath: in.HealthPath,
		Status: in.Status, Remark: in.Remark, AppIdent: in.AppIdent,
	}
}

// NodeInput 后端节点资源新增/编辑入参。
type NodeInput struct {
	Uuid     string       `json:"-"`         // 节点 UUID（导入回灌时记下被覆盖的既有节点，供重复行识别；不对外提交）
	Name     string       `json:"name"`      // 节点名称（唯一）
	Protocol NodeProtocol `json:"protocol"`  // 节点协议（http/https/tcp/grpc；空取 http）
	Address  string       `json:"address"`   // 节点地址（IP 或域名）
	Port     int          `json:"port"`      // 节点端口
	Remark   string       `json:"remark"`    // 备注
	AppIdent string       `json:"app_ident"` // 来源应用标识（自动创建时写入，一般不由前端提交）
	Status   enum.Status  `json:"status"`    // 状态
}
