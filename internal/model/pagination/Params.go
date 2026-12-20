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

// MaxPageSize 统一分页每页条数上限，防止超大 size 拖垮数据库与内存。
const MaxPageSize = 200

// ClampSize 统一归一化分页 size：<=0 使用默认值，>MaxPageSize 截断为上限。
func ClampSize(size, fallback int) int {
	if size <= 0 {
		return fallback
	}
	if size > MaxPageSize {
		return MaxPageSize
	}
	return size
}
