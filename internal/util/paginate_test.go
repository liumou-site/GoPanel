package util

import (
	"path/filepath"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/model/pagination"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

type pageRow struct {
	Id   uint   `gorm:"primaryKey;column:id"`
	Name string `gorm:"column:name"`
}

func (pageRow) TableName() string { return `util_page_row` }

func newPaginateDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "util.db")), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	if err := db.AutoMigrate(&pageRow{}); err != nil {
		t.Fatalf("建表失败: %v", err)
	}
	rows := []pageRow{}
	for i := 1; i <= 5; i++ {
		rows = append(rows, pageRow{Id: uint(i), Name: "row"})
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatalf("造数失败: %v", err)
	}
	return db
}

func TestPaginate(t *testing.T) {
	dbx := newPaginateDB(t)

	// 正常分页（含排序）
	rows := []*pageRow{}
	p, err := Paginate(dbx.Model(&pageRow{}), &pagination.Params{Page: 2, Size: 2, Order: `-id`}, &rows)
	if err != nil {
		t.Fatalf("Paginate 失败: %v", err)
	}
	if p.Total != 5 || p.Pages != 3 || p.Page != 2 || p.Size != 2 {
		t.Fatalf("分页信息异常: %+v", p)
	}
	if len(rows) != 2 || rows[0].Id != 3 || rows[1].Id != 2 {
		t.Fatalf("第二页内容异常: %+v", rows)
	}

	// 升序
	rows = nil
	if _, err := Paginate(dbx.Model(&pageRow{}), &pagination.Params{Page: 1, Size: 2, Order: `id`}, &rows); err != nil {
		t.Fatalf("升序分页失败: %v", err)
	}
	if len(rows) != 2 || rows[0].Id != 1 {
		t.Fatalf("升序内容异常: %+v", rows)
	}

	// 显式 DESC 后缀
	rows = nil
	if _, err := Paginate(dbx.Model(&pageRow{}), &pagination.Params{Page: 1, Size: 2, Order: `id DESC`}, &rows); err != nil {
		t.Fatalf("显式排序失败: %v", err)
	}
	if rows[0].Id != 5 {
		t.Fatalf("显式 DESC 未生效: %+v", rows)
	}

	// 非法分页：全量返回
	rows = nil
	p, err = Paginate(dbx.Model(&pageRow{}), &pagination.Params{Page: 0, Size: 0}, &rows)
	if err != nil || len(rows) != 5 || p.Total != 5 || p.Pages != 0 {
		t.Fatalf("非法分页应全量返回: %d %+v %v", len(rows), p, err)
	}

	// OrderClause：三种写法都要生成排序子句
	for _, order := range []string{`-id`, `id`, `id DESC`, `id ASC`} {
		q := OrderClause(dbx.Model(&pageRow{}), order)
		if _, ok := q.Statement.Clauses["ORDER BY"]; !ok {
			t.Fatalf("OrderClause(%q) 未生成排序子句", order)
		}
	}
}

func TestPaginateMaps(t *testing.T) {
	dbx := newPaginateDB(t)

	rows := []map[string]interface{}{}
	p, err := PaginateMaps(dbx.Model(&pageRow{}), &pagination.Params{Page: 2, Size: 2, Order: `-id`}, &rows)
	if err != nil {
		t.Fatalf("PaginateMaps 失败: %v", err)
	}
	if p.Total != 5 || p.Pages != 3 || len(rows) != 2 {
		t.Fatalf("PaginateMaps 分页异常: total=%d pages=%d rows=%d", p.Total, p.Pages, len(rows))
	}
	// 倒序第二页：id 3 / 2
	if first, ok := rows[0]["id"].(uint); !ok || first != 3 {
		t.Fatalf("PaginateMaps 排序异常: %v", rows[0]["id"])
	}
}
