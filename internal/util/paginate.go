// 纯 GORM 分页工具（无框架上下文，handler 自行组装响应）。
package util

import (
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/model/pagination"
	"gorm.io/gorm"
)

// Page 分页结果。
type Page struct {
	// Page 当前页码（从 1 起）
	Page int `json:"page"`
	// Size 每页条数
	Size int `json:"size"`
	// Total 符合条件的总记录数
	Total int64 `json:"total"`
	// Pages 总页数（由 Total/Size 向上取整得到）
	Pages int `json:"pages"`
}

// Paginate 执行 GORM 分页查询并返回分页信息。
// db 为「已含 Where 条件、不含 Order/Offset/Limit」的查询；
// order 支持 `-col`（降序）与 `col`（升序）；rows 为目标切片指针。
// page<1 或 size<1 时不分页（全量返回）。
func Paginate[T any](db *gorm.DB, params *pagination.Params, rows *[]*T) (*Page, error) {
	var total int64
	if err := db.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, err
	}
	p := &Page{Page: params.Page, Size: params.Size, Total: total}
	if params.Size > 0 {
		p.Pages = int((total + int64(params.Size) - 1) / int64(params.Size))
	}
	if strings.Compare(params.Order, "") != 0 {
		db = OrderClause(db, params.Order)
	}
	if params.Page > 0 && params.Size > 0 {
		db = db.Offset((params.Page - 1) * params.Size).Limit(params.Size)
	}
	if err := db.Session(&gorm.Session{}).Find(rows).Error; err != nil {
		return nil, err
	}
	return p, nil
}

// OrderClause 解析 `-col`/`col`/`col DESC` 为 GORM 排序子句。
func OrderClause(db *gorm.DB, order string) *gorm.DB {
	if strings.HasPrefix(order, "-") {
		return db.Order(strings.TrimPrefix(order, "-") + " DESC")
	}
	lower := strings.ToLower(order)
	if strings.HasSuffix(lower, " desc") || strings.HasSuffix(lower, " asc") {
		return db.Order(order)
	}
	return db.Order(order + " ASC")
}
