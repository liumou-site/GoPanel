package storeinstalled

import (
	"path/filepath"
	"testing"

	storedata "cnb.cool/liumou.site/GoPanel/internal/model/store"

	"cnb.cool/liumou.site/GoPanel/internal/config"
	"cnb.cool/liumou.site/GoPanel/internal/store"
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
	if err != nil || got.Status != "installed" {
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

func TestStoreInstalledDeleteUninstalled(t *testing.T) {
	newTestEnv(t)
	repo := New()

	// 旧版卸载遗留的三种状态记录：uninstalled 应被清理，其余保留
	rows := []*storedata.Installed{
		{Ident: "legacy-uninstalled", Version: "1.0.0", Status: "uninstalled"},
		{Ident: "running", Version: "1.0.0", Status: "installed"},
		{Ident: "broken", Version: "1.0.0", Status: "failed"},
	}
	for _, m := range rows {
		if err := repo.Upsert(m); err != nil {
			t.Fatalf("Upsert %s 失败: %v", m.Ident, err)
		}
	}

	n, err := repo.DeleteUninstalled()
	if err != nil || n != 1 {
		t.Fatalf("DeleteUninstalled 应清理 1 条: n=%d err=%v", n, err)
	}

	// 幂等：再清理为 0 条
	if n, err := repo.DeleteUninstalled(); err != nil || n != 0 {
		t.Fatalf("重复清理应幂等: n=%d err=%v", n, err)
	}

	idents, err := repo.ListIdents()
	if err != nil {
		t.Fatalf("ListIdents 失败: %v", err)
	}
	if idents["legacy-uninstalled"] {
		t.Fatal("uninstalled 记录应已删除")
	}
	if !idents["running"] || !idents["broken"] {
		t.Fatalf("installed/failed 记录应保留: %v", idents)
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
	if err != nil || total != 1 || len(got) != 1 || got[0].Ident != "caddy" {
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
