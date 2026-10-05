// Params.go 解析记录查询参数（函数之间调用使用）。
// 本域透传结构见 model.go，统一视图见 Responses.go。
package dnslink

// RecordQuery 解析记录列表查询（GET /manager/dns/records 拆解后的入参）
type RecordQuery struct {
	Source   string // 数据源：dnsgo（默认）/ account
	Account  string // DNS 账号 UUID（source=account 时必填）
	Domain   string // 域名（source=account 时必填）
	Host     string // 主机记录（模糊匹配）
	Type     string // 记录类型精确过滤
	Page     int
	PageSize int
}
