package sshhost

import (
	"path/filepath"
	"testing"

	bastiondata "cnb.cool/liumou.site/GoPanel/internal/model/bastion"

	"cnb.cool/liumou.site/GoPanel/internal/config"
	"cnb.cool/liumou.site/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "sshhost.db")})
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

func TestSshHost(t *testing.T) {
	newTestEnv(t)
	repo := New()
	for i, name := range []string{"prod-web", "prod-db", "dev-web"} {
		h := &bastiondata.Host{Name: name, Group: "prod", Host: "10.0.0.1", Port: 22, Username: "root"}
		if i == 2 {
			h.Group = "dev"
		}
		if err := repo.Create(h); err != nil {
			t.Fatalf("创建失败: %v", err)
		}
	}
	if err := repo.UpdateStatus(1, "ok", ""); err != nil {
		t.Fatalf("更新状态失败: %v", err)
	}
	got, err := repo.GetBy(&bastiondata.QueryRequest{ID: uintPtr(1)})
	if err != nil || got.Status != "ok" {
		t.Fatalf("状态未更新: %+v err=%v", got, err)
	}
	rows, total, err := repo.List(&bastiondata.QueryRequest{Group: strPtr("prod"), Page: 1, Size: 10})
	if err != nil || total != 2 || len(rows) != 2 {
		t.Fatalf("按分组查询异常: rows=%d total=%d err=%v", len(rows), total, err)
	}
	groups, err := repo.Groups()
	if err != nil || len(groups) != 2 {
		t.Fatalf("分组列表异常: %v err=%v", groups, err)
	}
	rows, total, err = repo.List(&bastiondata.QueryRequest{Keyword: "db", Page: 1, Size: 10})
	if err != nil || total != 1 || rows[0].Name != "prod-db" {
		t.Fatalf("关键词查询异常: rows=%d total=%d err=%v", len(rows), total, err)
	}
}

func uintPtr(v uint) *uint    { return &v }
func strPtr(v string) *string { return &v }
