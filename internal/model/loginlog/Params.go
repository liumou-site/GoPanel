// Package loginlog 登录日志域的数据结构定义。
//
// 四文件分块：
//   - Params.go    查询参数（无落库实体，实体见 internal/model/nging 登录日志表）
//   - Request.go   写操作请求体（入参）
//   - Responses.go 读操作响应体（出参）
//   - model.go     包说明
//
// handler / service / repository 直接引用本包类型（不使用别名）。
package loginlog

// ListParams 登录日志列表查询参数。
type ListParams struct {
	OwnerType string `json:"owner_type"` // 所有者类型
	Username  string `json:"username"`   // 用户名
	Success   string `json:"success"`    // 成功（Y/N）
	Page      int    `json:"page"`       // 页
	Size      int    `json:"size"`       // 大小
}
