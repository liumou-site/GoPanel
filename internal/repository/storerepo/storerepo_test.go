package storerepo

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
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "storerepo.db")})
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

func TestStoreRepoLifecycle(t *testing.T) {
	newTestEnv(t)
	repo := New()

	if n, err := repo.Count(&storedata.RepoQueryRequest{}); err != nil || n != 0 {
		t.Fatalf("初始计数异常: %d %v", n, err)
	}

	repo1 := &storedata.Repo{Name: "官方仓库", URL: "https://example.com/repo1.git", Enabled: "1", Priority: 1}
	if err := repo.Create(repo1); err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	repo2 := &storedata.Repo{Name: "镜像仓库", URL: "https://example.com/repo2.git", Enabled: "0", Priority: 2}
	if err := repo.Create(repo2); err != nil {
		t.Fatalf("创建失败: %v", err)
	}

	// 列表
	rows, total, err := repo.List(&storedata.RepoQueryRequest{Page: 1, Size: 10})
	if err != nil || total != 2 || len(rows) != 2 {
		t.Fatalf("列表异常: rows=%d total=%d err=%v", len(rows), total, err)
	}

	// 按名称过滤
	name := "官方仓库"
	byName, err := repo.GetBy(&storedata.RepoQueryRequest{Name: &name})
	if err != nil || byName == nil || strings.Compare(byName.URL, "https://example.com/repo1.git") != 0 {
		t.Fatalf("按名称查询异常: %+v %v", byName, err)
	}

	// 启用列表
	enabled, err := repo.ListEnabled()
	if err != nil || len(enabled) != 1 || strings.Compare(enabled[0].Name, "官方仓库") != 0 {
		t.Fatalf("启用列表异常: %d %v", len(enabled), err)
	}

	// 更新同步状态
	if err := repo.UpdateSyncState(repo1.Id, 3, ""); err != nil {
		t.Fatalf("更新同步状态失败: %v", err)
	}
	updated, _ := repo.GetBy(&storedata.RepoQueryRequest{ID: &repo1.Id})
	if updated == nil || updated.LastSyncAt == 0 {
		t.Fatalf("同步时间未更新: %+v", updated)
	}

	// 更新 + 删除
	repo1.Name = "官方仓库-新"
	if err := repo.Update(repo1); err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	if err := repo.Delete(repo1.Id); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if n, _ := repo.Count(&storedata.RepoQueryRequest{}); n != 1 {
		t.Fatalf("删除后应剩 1 条，实际 %d", n)
	}
}
