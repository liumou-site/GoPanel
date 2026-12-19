// 纯 GORM 分页工具（无框架上下文，handler 自行组装响应）。
package util

import (
	"regexp"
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

// orderIdentifierPattern 排序列名白名单形态：`col` 或 `table.col`，仅字母/数字/下划线。
var orderIdentifierPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)?$`)

// OrderClause 解析 `-col`/`col`/`col DESC` 为 GORM 排序子句。
//
// 排序字段会原样拼进 SQL 的 ORDER BY，**禁止**将请求参数直接传入；这里只接受
// 标识符形态（列名或 表.列名，方向仅 ASC/DESC），其它任何输入一律忽略、不改变查询，
// 防止调用方误把用户输入接进来时形成 SQL 注入（SEC-09）。
func OrderClause(db *gorm.DB, order string) *gorm.DB {
	col, dir := parseOrderClause(order)
	if strings.Compare(col, ``) == 0 {
		return db
	}
	return db.Order(col + ` ` + dir)
}

// parseOrderClause 解析排序表达式为（列名, 方向）；非法输入返回空列名。
func parseOrderClause(order string) (col, dir string) {
	fields := strings.Fields(strings.TrimSpace(order))
	switch len(fields) {
	case 1:
		token := fields[0]
		if strings.HasPrefix(token, `-`) {
			token = strings.TrimPrefix(token, `-`)
			if !orderIdentifierPattern.MatchString(token) {
				return ``, ``
			}
			return token, `DESC`
		}
		token = strings.TrimPrefix(token, `+`)
		if !orderIdentifierPattern.MatchString(token) {
			return ``, ``
		}
		return token, `ASC`
	case 2:
		if !orderIdentifierPattern.MatchString(fields[0]) {
			return ``, ``
		}
		switch strings.ToUpper(fields[1]) {
		case `ASC`:
			return fields[0], `ASC`
		case `DESC`:
			return fields[0], `DESC`
		default:
			return ``, ``
		}
	default:
		return ``, ``
	}
}
