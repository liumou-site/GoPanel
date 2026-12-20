// Params.go SSL 证书域的内部传参（函数之间调用使用）。
package certificate

import "cnb.cool/liumou178/GoPanel/internal/model/pagination"

// QueryRequest 证书列表查询参数
type QueryRequest struct {
	ID      *uint   `json:"id" form:"id"`           // ID
	Uuid    string  `json:"uuid" form:"uuid"`       // 全局标识
	Name    *string `json:"name" form:"name"`       // 名称
	Source  *string `json:"source" form:"source"`   // 来源
	Keyword string  `json:"keyword" form:"keyword"` // 名称 / 域名 模糊匹配
	Page    int     `json:"page" form:"page"`       // 页
	Size    int     `json:"size" form:"size"`       // 大小
}

// Normalize 规范化分页参数（size<0 表示不分页）
func (q *QueryRequest) Normalize() {
	if q.Page < 1 {
		q.Page = 1
	}
	q.Size = pagination.ClampSize(q.Size, 20)
}
