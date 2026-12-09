package storeinstalled

import (
	"path/filepath"
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "storeinstalled.db")})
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

func TestStoreInstalledLifecycle(t *testing.T) {
	newTestEnv(t)
	repo := New()

	inst := &storedata.Installed{Ident: "ddnsmanager", Version: "1.0.0", Status: "installing"}
	if err := repo.Upsert(inst); err != nil {
		t.Fatalf("Upsert 失败: %v", err)
	}
	if inst.Id == 0 {
		t.Fatal("Upsert 后应回填 ID")
	}

	// 幂等 upsert
	if err := repo.Upsert(inst); err != nil {
		t.Fatalf("二次 Upsert 失败: %v", err)
	}
	rows, total, err := repo.List(&storedata.InstalledQueryRequest{Page: 1, Size: 10})
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("列表异常: rows=%d total=%d err=%v", len(rows), total, err)
	}

	// 更新状态
	if err := repo.UpdateStatus(inst.Id, "installed", "ok"); err != nil {
		t.Fatalf("更新状态失败: %v", err)
	}
	got, err := repo.GetBy(&storedata.InstalledQueryRequest{ID: &inst.Id})
	if err != nil || strings.Compare(got.Status, "installed") != 0 {
		t.Fatalf("状态未更新: %+v %v", got, err)
	}

	// ListIdents
	idents, err := repo.ListIdents()
	if err != nil || !idents["ddnsmanager"] || len(idents) != 1 {
		t.Fatalf("ListIdents 异常: %v %v", idents, err)
	}

	// 删除
	if err := repo.Delete(inst.Id); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	remain, _, err := repo.List(&storedata.InstalledQueryRequest{Page: 1, Size: 10})
	if err != nil || len(remain) != 0 {
		t.Fatalf("删除后应为空，实际 %d %v", len(remain), err)
	}
}

func TestStoreInstalledKeywordFilter(t *testing.T) {
	newTestEnv(t)
	repo := New()

	rows := []*storedata.Installed{
		{Ident: "caddy", AppName: "Caddy", Version: "1.0.0", Status: "installed"},
		{Ident: "dbx", AppName: "DBX", Version: "1.0.0", Status: "installed"},
	}
	for _, m := range rows {
		if err := repo.Upsert(m); err != nil {
			t.Fatalf("Upsert %s 失败: %v", m.Ident, err)
		}
	}

	kw := "cadd"
	got, total, err := repo.List(&storedata.InstalledQueryRequest{Page: 1, Size: 10, Keyword: kw})
	if err != nil || total != 1 || len(got) != 1 || strings.Compare(got[0].Ident, "caddy") != 0 {
		t.Fatalf("按标识模糊筛选异常: total=%d rows=%+v err=%v", total, got, err)
	}

	kw = "dbx"
	_, total, err = repo.List(&storedata.InstalledQueryRequest{Page: 1, Size: 10, Keyword: kw})
	if err != nil || total != 1 {
		t.Fatalf("按名称筛选异常: total=%d err=%v", total, err)
	}

	kw = "不存在"
	_, total, err = repo.List(&storedata.InstalledQueryRequest{Page: 1, Size: 10, Keyword: kw})
	if err != nil || total != 0 {
		t.Fatalf("无命中应返回 0: total=%d err=%v", total, err)
	}
}

// 分类 / 类型 / 作者走 SQL 下发，关键字覆盖名称、标识、简介、作者、分类五处
func TestStoreInstalledFilterQuery(t *testing.T) {
	newTestEnv(t)
	repo := New()

	rows := []*storedata.Installed{
		{Ident: "mysql", AppName: "MySQL", Type: "docker", Status: "installed",
			Category: "数据库", Author: "官方", Summary: "开源关系型数据库"},
		{Ident: "console", AppName: "Console", Type: "binary", Status: "installed",
			Category: "工具", Author: "社区", Summary: "轻量运维控制台"},
	}
	for _, m := range rows {
		if err := repo.Upsert(m); err != nil {
			t.Fatalf("Upsert %s 失败: %v", m.Ident, err)
		}
	}

	cases := []struct {
		name  string
		query *storedata.InstalledQueryRequest
		want  string
	}{
		{"按分类", &storedata.InstalledQueryRequest{Category: strPtr("数据库")}, "mysql"},
		{"按类型", &storedata.InstalledQueryRequest{Type: strPtr("binary")}, "console"},
		{"按作者", &storedata.InstalledQueryRequest{Author: strPtr("社区")}, "console"},
		{"关键字命中简介", &storedata.InstalledQueryRequest{Keyword: "关系型"}, "mysql"},
		{"关键字命中分类", &storedata.InstalledQueryRequest{Keyword: "工具"}, "console"},
		{"关键字命中标识", &storedata.InstalledQueryRequest{Keyword: "cons"}, "console"},
	}
	for _, c := range cases {
		got, total, err := repo.List(&storedata.InstalledQueryRequest{
			Page: 1, Size: 10, Category: c.query.Category, Type: c.query.Type,
			Author: c.query.Author, Keyword: c.query.Keyword,
		})
		if err != nil || total != 1 || len(got) != 1 || strings.Compare(got[0].Ident, c.want) != 0 {
			t.Fatalf("%s 筛选异常: total=%d rows=%+v err=%v", c.name, total, got, err)
		}
	}

	// 组合条件互相收窄：分类 + 关键字同时命中才返回
	_, total, err := repo.List(&storedata.InstalledQueryRequest{
		Page: 1, Size: 10, Category: strPtr("数据库"), Keyword: "控制台",
	})
	if err != nil || total != 0 {
		t.Fatalf("组合筛选应无命中: total=%d err=%v", total, err)
	}
}

func strPtr(v string) *string { return &v }

// 回填只写非空列：商店描述缺字段时不能把已有副本覆盖成空
// （空串在 SQL 里是实打实的赋值，一旦写下去，分类 / 作者筛选就再也命中不了该记录）
func TestUpdateAppMetaSkipsEmpty(t *testing.T) {
	newTestEnv(t)
	repo := New()

	inst := &storedata.Installed{Ident: "mysql", AppName: "MySQL", Version: "1.0.0",
		Status: "installed", Category: "数据库", Summary: "关系型数据库", Author: "官方"}
	if err := repo.Upsert(inst); err != nil {
		t.Fatalf("Upsert 失败: %v", err)
	}

	// 只回填一个非空字段，其余传空串：空串必须被跳过
	if err := repo.UpdateAppMeta(inst.Id, map[string]string{
		"category": "数据库", "summary": "", "author": "",
	}); err != nil {
		t.Fatalf("UpdateAppMeta 失败: %v", err)
	}

	got, err := repo.GetBy(&storedata.InstalledQueryRequest{ID: &inst.Id})
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if strings.Compare(got.Summary, "关系型数据库") != 0 || strings.Compare(got.Author, "官方") != 0 {
		t.Fatalf("空值不该覆盖已有副本: summary=%q author=%q", got.Summary, got.Author)
	}

	// 全部为空时连 SQL 都不该发，旧值必须原样保留
	if err := repo.UpdateAppMeta(inst.Id, map[string]string{"category": ""}); err != nil {
		t.Fatalf("全空回填应幂等无操作: %v", err)
	}
	got, err = repo.GetBy(&storedata.InstalledQueryRequest{ID: &inst.Id})
	if err != nil || strings.Compare(got.Category, "数据库") != 0 {
		t.Fatalf("全空回填不应改动数据: category=%q err=%v", got.Category, err)
	}
}
