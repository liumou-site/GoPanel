// Params.go 上游域的内部传参（函数之间调用使用）。
package upstream

// QueryRequest 上游列表查询参数
type QueryRequest struct {
	// 实体字段（精确匹配，指针类型；nil 表示不筛选）
	ID       *uint   `json:"id" form:"id"`             // ID
	Name     *string `json:"name" form:"name"`         // 名称
	Protocol *string `json:"protocol" form:"protocol"` // 协议（tcp/udp/all）
	Status   *string `json:"status" form:"status"`     // 状态
	Online   *string `json:"online" form:"online"`     // 是否在线

	// 扩展查询字段
	IDs      []uint  `json:"-" form:"-"`                 // 批量主键查询（避免逐条查询）
	AppIdent *string `json:"-" form:"-"`                 // 来源应用标识（商店应用自动创建的上游）
	LikeName string  `json:"like_name" form:"like_name"` // 名称模糊匹配
	LikeNode string  `json:"like_node" form:"like_node"` // 后端节点地址/名称模糊匹配
	Page     int     `json:"page" form:"page"`           // 页
	Size     int     `json:"size" form:"size"`           // 大小
}

// Normalize 规范化分页参数（size<0 表示不分页）
func (q *QueryRequest) Normalize() {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.Size == 0 {
		q.Size = 20
	}
}

// NodeQueryRequest 上游节点查询参数
type NodeQueryRequest struct {
	UpstreamID  *uint   `json:"upstream_id" form:"upstream_id"`   // 上游ID
	ID          *uint   `json:"id" form:"id"`                     // ID
	Name        *string `json:"name" form:"name"`                 // 名称
	Status      *string `json:"status" form:"status"`             // 状态
	Online      *string `json:"online" form:"online"`             // 是否在线
	LikeAddress string  `json:"like_address" form:"like_address"` // 节点地址模糊匹配
	UpstreamIDs []uint  `json:"-" form:"-"`                       // 批量查询多个上游的节点（避免逐上游查询）
	Page        int     `json:"page" form:"page"`                 // 页
	Size        int     `json:"size" form:"size"`                 // 大小
}

// Normalize 规范化分页参数
func (q *NodeQueryRequest) Normalize() {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.Size < 1 {
		q.Size = 50
	}
}
