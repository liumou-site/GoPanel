// Params.go 反向代理域的内部传参（函数之间调用使用）。
package proxy

import "cnb.cool/liumou178/GoPanel/internal/model/pagination"

// QueryRequest 反向代理列表查询参数
type QueryRequest struct {
	ID     *uint   `json:"id" form:"id"`         // ID
	Uuid   string  `json:"uuid" form:"uuid"`     // 全局标识
	Name   *string `json:"name" form:"name"`     // 名称
	Type   *string `json:"type" form:"type"`     // 密钥类型
	Status *string `json:"status" form:"status"` // 状态

	LikeName     string  `json:"like_name" form:"like_name"`         // 模糊名
	LikeDomain   string  `json:"like_domain" form:"like_domain"`     // 域名模糊匹配
	DeployTarget *string `json:"deploy_target" form:"deploy_target"` // 落盘目标键精确匹配（如 caddy@native / openresty@docker:openresty）
	ConfFile     *string `json:"conf_file" form:"conf_file"`         // 配置文件路径精确匹配（扫描同步按文件对齐）
	Page         int     `json:"page" form:"page"`                   // 页
	Size         int     `json:"size" form:"size"`                   // 大小
}

// Normalize 规范化分页参数
func (q *QueryRequest) Normalize() {
	if q.Page < 1 {
		q.Page = 1
	}
	q.Size = pagination.ClampSize(q.Size, 20)
}
