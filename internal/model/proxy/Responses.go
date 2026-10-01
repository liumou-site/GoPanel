// Responses.go 反向代理域的读操作响应体（出参）。
package proxy

// BindItem 代理绑定的上游项（前端提交格式）
type BindItem struct {
	UpstreamId uint   `json:"upstream_id"` // 上游ID
	Weight     int    `json:"weight"`      // 权重
	Backup     string `json:"backup"`      // 备份路径
}

// UpstreamItem 代理详情中的上游项（含绑定信息与节点 dial 汇总）
type UpstreamItem struct {
	Id       uint   `json:"id"`       // 主键ID
	Name     string `json:"name"`     // 名称
	Protocol string `json:"protocol"` // 协议（tcp/udp/all）
	Online   string `json:"online"`   // 是否在线
	Weight   int    `json:"weight"`   // 权重
	Backup   string `json:"backup"`   // 备份路径
	BindId   uint   `json:"bind_id"`  // 绑定ID
	Dial     string `json:"dial"`     // 节点 dial 汇总（host:port，空格分隔）
}

// CreateResult 新增反向代理响应。
type CreateResult struct {
	ID uint `json:"id"` // ID
}

// ViewResult 反向代理详情响应（代理配置 + 上游节点项）。
type ViewResult struct {
	Proxy     *ReverseProxy   `json:"proxy"`     // 站点配置
	Upstreams []*UpstreamItem `json:"upstreams"` // 上游组数量
}
