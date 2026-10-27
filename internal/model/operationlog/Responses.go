// Responses.go 操作日志域的读操作响应体（出参）。
//
// 列表直接返回实体 ngingdata.OperationLog，由 handler 组装分页信封。
package operationlog

import ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"

// ListResult 列表分页信封。
type ListResult struct {
	List  []*ngingdata.OperationLog `json:"list"`  // 列表
	Total int64                     `json:"total"` // 总数
	Page  int                       `json:"page"`  // 当前页
	Size  int                       `json:"size"`  // 每页条数
}

// CleanResponse 清理结果。
type CleanResponse struct {
	Deleted  int64 `json:"deleted"`  // 删除条数
	KeepDays int   `json:"keepDays"` // 实际生效的保留天数（0=清空全部）
}

// Option 筛选项（分类 / 动作的取值与中文名）。
type Option struct {
	Value string `json:"value"` // 取值
	Label string `json:"label"` // 中文名
}

// MetaResponse 筛选项元数据（前端筛选控件与文案映射）。
type MetaResponse struct {
	Categories []Option `json:"categories"` // 事件分类
	Actions    []Option `json:"actions"`    // 动作标识
}
