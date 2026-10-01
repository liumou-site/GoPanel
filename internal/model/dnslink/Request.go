// Request.go dns-go 联动域的写操作请求体（入参）。
package dnslink

// RecordAddRequest 新增解析记录请求（对应 dns-go CreateDomainRecordRequest）。
type RecordAddRequest struct {
	DomainID uint   `json:"domain_id"` // 域名ID
	Host     string `json:"host"`      // 主机记录
	Type     string `json:"type"`      // 密钥类型
	Value    string `json:"value"`     // 档位
	TTL      int    `json:"ttl"`       // TTL（秒）
	Status   string `json:"status"`    // 状态
	Remark   string `json:"remark"`    // 备注
}

// RecordEditRequest 更新解析记录请求（前端编辑弹窗仅提交记录值与 TTL）。
type RecordEditRequest struct {
	Value string `json:"value"` // 档位
	TTL   int    `json:"ttl"`   // TTL（秒）
}
