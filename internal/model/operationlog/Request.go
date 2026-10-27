// Request.go 操作日志域的写操作请求体（入参）。
package operationlog

// CleanRequest 清理历史操作日志（DELETE /operation-log）。
//
// KeepDays <= 0 时按 DefaultKeepDays 保留；显式传 all=true 才清空全部，
// 避免「参数没带」被当成「删光」。Category 为空表示所有分类。
type CleanRequest struct {
	KeepDays int    `json:"keepDays"` // 保留天数（<=0 用默认值）
	Category string `json:"category"` // 只清理该分类（空=全部）
	All      bool   `json:"all"`      // 清空全部（忽略 KeepDays）
}
