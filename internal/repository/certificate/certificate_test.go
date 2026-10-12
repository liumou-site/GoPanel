package certificate

import (
	"path/filepath"
	"testing"

	certificatedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/certificate"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/config"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "cert.db")})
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

func TestCertificate(t *testing.T) {
	newTestEnv(t)
	repo := New()
	c := &certificatedata.Certificate{Name: "example.com", Source: "manual", Domains: "example.com,www.example.com"}
	if err := repo.Create(c); err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	got, err := repo.GetBy(&certificatedata.QueryRequest{Uuid: c.Uuid})
	if err != nil || got.Name != "example.com" {
		t.Fatalf("查询异常: %v", err)
	}
	rows, total, err := repo.List(&certificatedata.QueryRequest{Keyword: "example", Page: 1, Size: 10})
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("关键词查询异常: rows=%d total=%d err=%v", len(rows), total, err)
	}
	all, err := repo.ListAll()
	if err != nil || len(all) != 1 {
		t.Fatalf("ListAll 异常: len=%d err=%v", len(all), err)
	}
	if err := repo.DeleteByUuid(c.Uuid); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
}
