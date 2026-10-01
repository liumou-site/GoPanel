// model.go dns-go 联动域的领域结构体说明。
//
// 面板不直接管理解析记录，而是通过 dns-go 的开放接口读写，
// 因此本包结构体与 dns-go 的响应/请求字段一一对应（透传语义）。
package dnslink

import "encoding/json"

// Record dns-go 解析记录（联动响应条目 + 对外视图）。
type Record struct {
	ID         uint   `json:"id"`               // ID
	DomainID   uint   `json:"domain_id"`        // 域名ID
	Host       string `json:"host"`             // 主机记录
	Type       string `json:"type"`             // 密钥类型
	Value      string `json:"value"`            // 档位
	TTL        int    `json:"ttl"`              // TTL（秒）
	Status     string `json:"status"`           // 状态
	Remark     string `json:"remark,omitempty"` // 备注
	CreatedAt  int64  `json:"created_at"`       // 创建时间（Unix 秒）
	UpdatedAt  int64  `json:"updated_at"`       // 更新时间
	DomainName string `json:"domain_name"`      // 域名
	FullDomain string `json:"full_domain"`      // 完整域名
}

// RecordList dns-go 灵活查询响应 data（DomainRecordListResponse）。
type RecordList struct {
	Total int64     `json:"total"` // 总计
	Items []*Record `json:"items"` // 解析记录列表
}

// Envelope dns-go 统一响应信封（pkg.Response）。
type Envelope struct {
	Success bool            `json:"success"`        // 成功（Y/N）
	Code    int             `json:"code"`           // 验证码
	Message string          `json:"message"`        // 消息
	Data    json.RawMessage `json:"data,omitempty"` // 响应数据
}
