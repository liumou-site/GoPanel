package storeapp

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
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "storeapp.db")})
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

func TestStoreAppLifecycle(t *testing.T) {
	newTestEnv(t)
	repo := New()

	app1 := &storedata.App{
		Ident: "ddnsmanager", Name: "DDNS 管理器", RepoKey: "https://example.com/repo1.git",
		Category: "network", Version: "1.0.0", Homepage: "https://example.com/ddns",
		Description: "动态 DNS", Icon: "ddns.png",
	}
	app2 := &storedata.App{
		Ident: "webssh", Name: "Web SSH", RepoKey: "https://example.com/repo1.git",
		Category: "tool", Version: "2.0.0", Description: "浏览器 SSH",
	}
	for _, a := range []*storedata.App{app1, app2} {
		if err := repo.Upsert(a); err != nil {
			t.Fatalf("Upsert 失败: %v", err)
		}
	}

	// 列表
	rows, err := repo.List(&storedata.AppQueryRequest{Page: 1, Size: 10})
	if err != nil || len(rows) != 2 {
		t.Fatalf("列表异常: %d %v", len(rows), err)
	}

	// 按分类过滤
	category := "network"
	network, err := repo.List(&storedata.AppQueryRequest{Category: &category})
	if err != nil || len(network) != 1 || strings.Compare(network[0].Ident, "ddnsmanager") != 0 {
		t.Fatalf("按分类过滤异常: %d %v", len(network), err)
	}

	// 分类统计
	cats, err := repo.ListCategories()
	if err != nil || len(cats) != 2 || cats["network"] != 1 || cats["tool"] != 1 {
		t.Fatalf("分类统计异常: %v %v", cats, err)
	}

	// 计数
	if n, err := repo.Count(); err != nil || n != 2 {
		t.Fatalf("计数异常: %d %v", n, err)
	}

	// 按仓库删除（保留 keep 列表）
	if err := repo.DeleteByRepoKeyExcept("https://example.com/repo1.git", []string{"webssh"}); err != nil {
		t.Fatalf("按仓库删除失败: %v", err)
	}
	remain, _ := repo.List(&storedata.AppQueryRequest{Page: 1, Size: 10})
	if len(remain) != 1 || strings.Compare(remain[0].Ident, "webssh") != 0 {
		t.Fatalf("保留列表异常: %+v", remain)
	}

	// 全量删除
	if err := repo.DeleteByRepoKey("https://example.com/repo1.git"); err != nil {
		t.Fatalf("全量删除失败: %v", err)
	}
	empty, _ := repo.List(&storedata.AppQueryRequest{Page: 1, Size: 10})
	if len(empty) != 0 {
		t.Fatalf("删除后应为空: %d", len(empty))
	}
}
