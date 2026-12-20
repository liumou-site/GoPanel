// Params.go 堡垒机域的内部传参（函数之间调用使用）。
package bastion

import "cnb.cool/liumou178/GoPanel/internal/model/pagination"

// QueryRequest 主机查询参数
type QueryRequest struct {
	Uuid      string  `json:"uuid" form:"uuid"`             // 全局标识
	Name      *string `json:"name" form:"name"`             // 名称
	GroupUuid string  `json:"group_uuid" form:"group_uuid"` // 分组UUID
	Status    *string `json:"status" form:"status"`         // 状态

	LikeName string `json:"like_name" form:"like_name"` // 模糊名
	Keyword  string `json:"keyword" form:"keyword"`     // 名称 / 地址 / 用户 模糊匹配
	Page     int    `json:"page" form:"page"`           // 页
	Size     int    `json:"size" form:"size"`           // 大小
}

// Normalize 规范化分页参数（size<0 表示不分页）
func (q *QueryRequest) Normalize() {
	if q.Page < 1 {
		q.Page = 1
	}
	q.Size = pagination.ClampSize(q.Size, 20)
}
