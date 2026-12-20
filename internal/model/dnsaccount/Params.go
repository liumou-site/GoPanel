// Params.go 云平台 DNS 账号域的内部传参（函数之间调用使用）。
package dnsaccount

import (
	"cnb.cool/liumou178/GoPanel/internal/model/enum"
	"cnb.cool/liumou178/GoPanel/internal/model/pagination"
)

// QueryRequest 账号列表查询参数
type QueryRequest struct {
	ID       *uint        `json:"id" form:"id"`             // ID
	Uuid     string       `json:"uuid" form:"uuid"`         // 全局标识
	Name     *string      `json:"name" form:"name"`         // 名称
	Provider *string      `json:"provider" form:"provider"` // 提供商
	Enabled  *enum.Switch `json:"enabled" form:"enabled"`   // 启用
	// ConnStatus 连接状态过滤（unknown / ok / fail，见 model 常量）
	ConnStatus *string `json:"conn_status" form:"conn_status"`
	Keyword    string  `json:"keyword" form:"keyword"` // 关键字
	Page       int     `json:"page" form:"page"`       // 页
	Size       int     `json:"size" form:"size"`       // 大小
}

// ConnStatusParams 连接状态回写参数（单条 UPDATE，避免覆盖凭据等字段）
type ConnStatusParams struct {
	Uuid    string `json:"uuid"`    // 全局标识
	Status  string `json:"status"`  // 连接状态：unknown/ok/fail
	Message string `json:"message"` // 结果描述（失败时为厂商错误摘要）
	Latency int64  `json:"latency"` // 探测耗时（毫秒）
	Checked uint   `json:"checked"` // 检测时间（Unix 秒）
}

// Normalize 规范化分页参数
func (q *QueryRequest) Normalize() {
	if q.Page < 1 {
		q.Page = 1
	}
	q.Size = pagination.ClampSize(q.Size, 20)
}
