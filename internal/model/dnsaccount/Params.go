// Params.go 云平台 DNS 账号域的内部传参（函数之间调用使用）。
package dnsaccount

// QueryRequest 账号列表查询参数
type QueryRequest struct {
	ID       *uint   `json:"id" form:"id"`             // ID
	Uuid     string  `json:"uuid" form:"uuid"`         // 全局标识
	Name     *string `json:"name" form:"name"`         // 名称
	Provider *string `json:"provider" form:"provider"` // 提供商
	Enabled  *string `json:"enabled" form:"enabled"`   // 启用
	Keyword  string  `json:"keyword" form:"keyword"`   // 关键字
	Page     int     `json:"page" form:"page"`         // 页
	Size     int     `json:"size" form:"size"`         // 大小
}

// Normalize 规范化分页参数
func (q *QueryRequest) Normalize() {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.Size == 0 {
		q.Size = 20
	}
}
