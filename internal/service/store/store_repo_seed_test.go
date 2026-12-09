package service

import (
	"path/filepath"
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	"cnb.cool/liumou178/GoPanel/internal/config"
	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
	storereporepo "cnb.cool/liumou178/GoPanel/internal/repository/storerepo"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// newStoreTestEnv 建临时 SQLite 并完成迁移（本包测试共用前置）。
func newStoreTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "store.db")})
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

// TestEnsureOfficialRepoSeedsOnce 首次预置成功、二次调用幂等、用户删除后不再重建
func TestEnsureOfficialRepoSeedsOnce(t *testing.T) {
	newStoreTestEnv(t)
	svc := &StoreService{}

	repo := svc.EnsureOfficialRepo()
	if repo == nil {
		t.Fatal("首次调用应预置中心商店仓库源")
	}
	if strings.Compare(repo.Official, `1`) != 0 || strings.Compare(repo.Enabled, `1`) != 0 {
		t.Fatalf("预置仓库源应为中心商店且启用: %+v", repo)
	}
	if strings.Compare(repo.Name, OfficialStoreName) != 0 || strings.Compare(repo.URL, OfficialStoreURL) != 0 {
		t.Fatalf("预置仓库源名称或地址不符: %+v", repo)
	}

	if again := svc.EnsureOfficialRepo(); again != nil {
		t.Fatalf("二次调用应跳过，实际写入: %+v", again)
	}
	if n, err := storereporepo.New().Count(&storedata.RepoQueryRequest{}); err != nil || n != 1 {
		t.Fatalf("预置后仓库源应恰有 1 条: %d %v", n, err)
	}

	if err := storereporepo.New().Delete(repo.Id); err != nil {
		t.Fatalf("删除仓库源失败: %v", err)
	}
	if third := svc.EnsureOfficialRepo(); third != nil {
		t.Fatalf("用户删除后不应自动重建: %+v", third)
	}
	if n, _ := storereporepo.New().Count(&storedata.RepoQueryRequest{}); n != 0 {
		t.Fatalf("删除后应保持为空，实际 %d 条", n)
	}
	if row, err := kvrepo.New().GetByKeyOptional(storeSeedKVType, officialSeededKVKey); err != nil || row == nil {
		t.Fatalf("预置标记应已落库: %+v %v", row, err)
	}
}

// TestEnsureOfficialRepoSkipsSameName 已有同名仓库源时跳过预置且不报错
func TestEnsureOfficialRepoSkipsSameName(t *testing.T) {
	newStoreTestEnv(t)
	name := OfficialStoreName
	existing := &storedata.Repo{Name: name, URL: "https://example.com/store", Enabled: `1`}
	if err := storereporepo.New().Create(existing); err != nil {
		t.Fatalf("写入同名仓库源失败: %v", err)
	}
	if repo := (&StoreService{}).EnsureOfficialRepo(); repo != nil {
		t.Fatalf("同名仓库源已存在时应跳过: %+v", repo)
	}
	if n, _ := storereporepo.New().Count(&storedata.RepoQueryRequest{}); n != 1 {
		t.Fatalf("不应新增仓库源，实际 %d 条", n)
	}
}

// TestSyncRepoAsyncNilRepo 空仓库源同步应安全返回（不 panic、不触碰数据库）
func TestSyncRepoAsyncNilRepo(t *testing.T) {
	(&StoreService{}).SyncRepoAsync(nil)
}
