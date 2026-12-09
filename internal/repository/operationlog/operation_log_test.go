package operationlog

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/model/operationlog"
	"cnb.cool/liumou178/GoPanel/internal/store"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "operationlog.db")})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)
	if err := store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
}

func TestOperationLogCRUD(t *testing.T) {
	newTestEnv(t)
	repo := New()

	now := util.ToUint(time.Now().Unix())
	rows := []*ngingdata.OperationLog{
		{Category: "write", Action: "create", Username: "admin", Path: "/api/apps", Success: "Y", IpAddress: "10.0.0.1", Day: "2026-11-09", Created: now - 3600},
		{Category: "block", Action: "block_entry", Username: "admin", Path: "/api/a_b", Success: "N", IpAddress: "10.0.0.2", Day: "2026-11-09", Created: now},
	}
	for _, m := range rows {
		if err := repo.Add(m); err != nil {
			t.Fatalf("写入失败: %v", err)
		}
	}

	// 未传 Created 自动补当前时间
	auto := &ngingdata.OperationLog{Category: "login", Action: "login", Username: "root", Success: "Y"}
	if err := repo.Add(auto); err != nil {
		t.Fatalf("写入失败: %v", err)
	}
	if auto.Created == 0 {
		t.Fatalf("Add 未自动填充 Created")
	}

	// 全量列表（倒序）
	all, page, err := repo.List(&operationlog.ListParams{Page: 1, Size: 10})
	if err != nil || len(all) != 3 || page.Total != 3 {
		t.Fatalf("全量列表异常: rows=%d total=%d err=%v", len(all), page.Total, err)
	}
	if strings.Compare(all[0].Category, "login") != 0 {
		t.Fatalf("列表应按 created 倒序，首条为 %s", all[0].Category)
	}

	// 各过滤维度
	cases := []struct {
		name   string
		params operationlog.ListParams
		want   int
	}{
		{"按分类", operationlog.ListParams{Category: "block", Page: 1, Size: 10}, 1},
		{"按动作", operationlog.ListParams{Action: "create", Page: 1, Size: 10}, 1},
		{"按用户", operationlog.ListParams{Username: "root", Page: 1, Size: 10}, 1},
		{"按IP", operationlog.ListParams{IP: "10.0.0.1", Page: 1, Size: 10}, 1},
		{"按成功", operationlog.ListParams{Success: "N", Page: 1, Size: 10}, 1},
		{"按日期", operationlog.ListParams{Day: "2026-11-09", Page: 1, Size: 10}, 2},
	}
	for _, c := range cases {
		got, _, err := repo.List(&c.params)
		if err != nil || len(got) != c.want {
			t.Fatalf("%s 异常: got=%d want=%d err=%v", c.name, len(got), c.want, err)
		}
	}

	// 路径模糊匹配（LIKE 通配符转义：a_b 只命中字面量）
	hit, _, err := repo.List(&operationlog.ListParams{Path: "/api/a_b", Page: 1, Size: 10})
	if err != nil || len(hit) != 1 {
		t.Fatalf("路径模糊匹配应只命中 1 条: %d %v", len(hit), err)
	}
}

func TestOperationLogDeleteBefore(t *testing.T) {
	newTestEnv(t)
	repo := New()

	now := util.ToUint(time.Now().Unix())
	old := &ngingdata.OperationLog{Category: "write", Username: "old", Created: now - 72*3600}
	newer := &ngingdata.OperationLog{Category: "write", Username: "new", Created: now}
	for _, m := range []*ngingdata.OperationLog{old, newer} {
		if err := repo.Add(m); err != nil {
			t.Fatalf("写入失败: %v", err)
		}
	}

	// 按分类收窄：只清 block，write 不受影响
	if _, err := repo.DeleteBefore(time.Unix(int64(now), 0), "block"); err != nil {
		t.Fatalf("清理失败: %v", err)
	}
	remain, _, err := repo.List(&operationlog.ListParams{Page: 1, Size: 10})
	if err != nil || len(remain) != 2 {
		t.Fatalf("分类收窄清理后应剩 2 条，实际 %d %v", len(remain), err)
	}

	// 不限分类：清掉 48h 前的记录
	n, err := repo.DeleteBefore(time.Unix(int64(now-48*3600), 0), "")
	if err != nil || n != 1 {
		t.Fatalf("删除条数异常: n=%d err=%v", n, err)
	}
	remain, _, err = repo.List(&operationlog.ListParams{Page: 1, Size: 10})
	if err != nil || len(remain) != 1 || strings.Compare(remain[0].Username, "new") != 0 {
		t.Fatalf("清理后应剩 1 条 new，实际 %d %v", len(remain), err)
	}
}

func TestEscapeLike(t *testing.T) {
	cases := map[string]string{
		`/api/a_b`: `/api/a\_b`,
		`100%`:     `100\%`,
		`a\b`:      `a\\b`,
	}
	for in, want := range cases {
		if got := escapeLike(in); strings.Compare(got, want) != 0 {
			t.Fatalf("escapeLike(%q) = %q, want %q", in, got, want)
		}
	}
}
