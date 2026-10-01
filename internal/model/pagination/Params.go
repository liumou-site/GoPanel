// Package pagination 通用分页参数。
//
// 供 repository / service 内部工具（util.Paginate）与各域查询复用。
package pagination

// Params 分页查询参数。
type Params struct {
	Page  int    `json:"page"`  // 页
	Size  int    `json:"size"`  // 大小
	Order string `json:"order"` // 排序
}
