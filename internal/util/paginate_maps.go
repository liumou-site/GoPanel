// JOIN 等动态行（无固定模型）的分页变体。
package util

import (
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/model/pagination"
	"gorm.io/gorm"
)

// PaginateMaps 执行分页查询，返回按列名为 key 的 map 行。
// 适用于 JOIN 动态行（如验证码 LEFT JOIN 发信日志）。
func PaginateMaps(db *gorm.DB, params *pagination.Params, rows *[]map[string]interface{}) (*Page, error) {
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
