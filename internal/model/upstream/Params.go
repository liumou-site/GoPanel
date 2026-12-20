// Params.go 上游域的内部传参（函数之间调用使用）。
package upstream

import "cnb.cool/liumou178/GoPanel/internal/model/pagination"

// QueryRequest 上游列表查询参数
type QueryRequest struct {
	// 实体字段（精确匹配，指针类型；nil 表示不筛选）
	ID       *uint   `json:"id" form:"id"`             // ID
	Uuid     string  `json:"uuid" form:"uuid"`         // 全局标识
	Name     *string `json:"name" form:"name"`         // 名称
	Protocol *string `json:"protocol" form:"protocol"` // 节点协议筛选（按绑定的后端节点过滤）
	Status   *string `json:"status" form:"status"`     // 状态
	Online   *string `json:"online" form:"online"`     // 是否在线

	// 扩展查询字段
	IDs      []uint   `json:"-" form:"-"`                 // 批量主键查询（避免逐条查询）
	Uuids    []string `json:"-" form:"-"`                 // 批量UUID查询
	AppIdent *string  `json:"-" form:"-"`                 // 来源应用标识（商店应用自动创建的上游）
	LikeName string   `json:"like_name" form:"like_name"` // 名称模糊匹配
	LikeNode string   `json:"like_node" form:"like_node"` // 后端节点地址/名称模糊匹配
	Page     int      `json:"page" form:"page"`           // 页
	Size     int      `json:"size" form:"size"`           // 大小
}

// Normalize 规范化分页参数（size<0 表示不分页）
func (q *QueryRequest) Normalize() {
	if q.Page < 1 {
		q.Page = 1
	}
	q.Size = pagination.ClampSize(q.Size, 20)
}

// NodeQueryRequest 后端节点资源查询参数
type NodeQueryRequest struct {
	ID          *uint    `json:"id" form:"id"`                     // ID
	Uuid        string   `json:"uuid" form:"uuid"`                 // 全局标识
	Name        *string  `json:"name" form:"name"`                 // 名称（精确）
	Protocol    *string  `json:"protocol" form:"protocol"`         // 节点协议（http/https/tcp/grpc）
	Address     *string  `json:"-" form:"-"`                       // 地址（精确，导入复用判断用）
	Port        *int     `json:"-" form:"-"`                       // 端口（精确，导入复用判断用）
	Status      *string  `json:"status" form:"status"`             // 状态
	Online      *string  `json:"online" form:"online"`             // 是否在线
	AppIdent    *string  `json:"-" form:"-"`                       // 来源应用标识（商店应用自动创建的节点）
	Uuids       []string `json:"-" form:"-"`                       // 批量UUID查询
	LikeName    string   `json:"like_name" form:"like_name"`       // 名称模糊匹配
	LikeAddress string   `json:"like_address" form:"like_address"` // 节点地址模糊匹配
	Page        int      `json:"page" form:"page"`                 // 页
	Size        int      `json:"size" form:"size"`                 // 大小
}

// Normalize 规范化分页参数
func (q *NodeQueryRequest) Normalize() {
	if q.Page < 1 {
		q.Page = 1
	}
	q.Size = pagination.ClampSize(q.Size, 50)
}

// EnsureNodeParams EnsureNode 按名称/地址端口幂等获取或创建节点的内部参数。
type EnsureNodeParams struct {
	// Name 节点名称（已存在则直接复用）
	Name string
	// Protocol 节点协议（空取 http）
	Protocol NodeProtocol
	// Address 节点地址
	Address string
	// Port 节点端口
	Port int
	// AppIdent 来源应用标识
	AppIdent string
	// Remark 备注
	Remark string
	// Status 新建节点的初始状态（空取默认 enabled）
	Status string
}
