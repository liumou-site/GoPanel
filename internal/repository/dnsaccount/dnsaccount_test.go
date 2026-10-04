package dnsaccount

import (
	"path/filepath"
	"testing"

	dnsaccountdata "cnb.cool/liumou.site/GoPanel/internal/model/dnsaccount"

	"cnb.cool/liumou.site/GoPanel/internal/config"
	"cnb.cool/liumou.site/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "dns.db")})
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

func TestDNSAccount(t *testing.T) {
	newTestEnv(t)
	repo := New()
	a := &dnsaccountdata.Account{Name: "aliyun-1", Provider: "aliyun", AccessKey: "LTAI-test", Enabled: "on"}
	if err := repo.Create(a); err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	got, err := repo.GetBy(&dnsaccountdata.QueryRequest{Uuid: a.Uuid})
	if err != nil || got.Name != "aliyun-1" {
		t.Fatalf("查询异常: %v", err)
	}
	n, err := repo.CountEnabled("aliyun")
	if err != nil || n != 1 {
		t.Fatalf("启用计数异常: n=%d err=%v", n, err)
	}
	rows, total, err := repo.List(&dnsaccountdata.QueryRequest{Provider: strPtr("aliyun"), Page: 1, Size: 10})
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("按厂商查询异常: rows=%d total=%d err=%v", len(rows), total, err)
	}
	if err := repo.DeleteByUuid(a.Uuid); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
}

func strPtr(v string) *string { return &v }
