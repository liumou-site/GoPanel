// Responses.go 反向代理域的读操作响应体（出参）。
package proxy

import "cnb.cool/liumou178/GoPanel/internal/model/enum"

// UpstreamItem 代理详情中的上游项（节点 dial 汇总）。
type UpstreamItem struct {
	Uuid     string      `json:"uuid"`     // 上游全局标识
	Name     string      `json:"name"`     // 名称
	Protocol string      `json:"protocol"` // 协议（http/https/grpc/tcp）
	Online   enum.Online `json:"online"`   // 是否在线
	Dial     string      `json:"dial"`     // 节点 dial 汇总（host:port，空格分隔）
}

// CreateResult 新增反向代理响应。
type CreateResult struct {
	Uuid string `json:"uuid"` // UUID
}

// ViewResult 反向代理详情响应（代理配置 + 绑定的单个上游项）。
type ViewResult struct {
	Proxy    *ReverseProxy `json:"proxy"`    // 站点配置
	Upstream *UpstreamItem `json:"upstream"` // 绑定的上游组（空=未绑定）
}
