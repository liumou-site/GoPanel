// Package operationlog 操作日志域的领域说明与常量。
//
// 日志实体（gopanel_operation_log）定义在 internal/model/nging；
// 本包承载查询参数、请求体与对外响应视图，handler / service / repository
// 直接引用本包类型（不使用别名）。
//
// 记录口径：只记「谁、何时、从哪、做了什么、结果如何」，不记请求体与
// 响应体 —— 面板接口载荷里常有口令、私钥与 API Key，落进日志等于把
// 凭据又抄了一份到库表里。
package operationlog

// 默认与上限
const (
	// DefaultKeepDays 清理时未指定保留天数则保留最近 30 天
	DefaultKeepDays = 30
	// DefaultPageSize 列表默认每页条数
	DefaultPageSize = 20
	// MaxPageSize 列表每页条数上限
	MaxPageSize = 200
	// MaxPathLen 请求路径落库上限（超长截断，防止异常请求撑爆列宽）
	MaxPathLen = 200
	// MaxMsgLen 结果说明落库上限
	MaxMsgLen = 255
	// MaxUALen User-Agent 落库上限
	MaxUALen = 255
)

// Normalize 规范化查询参数（默认分页、上限收敛）。
func (p *ListParams) Normalize() {
	if p.Page <= 0 {
		p.Page = 1
	}
	if p.Size <= 0 {
		p.Size = DefaultPageSize
	}
	if p.Size > MaxPageSize {
		p.Size = MaxPageSize
	}
}
