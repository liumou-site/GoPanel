// store_image_tag_sync_test.go 校验商店同步的版本边界：
// 同步只读商店仓库里的清单，不再逐个应用请求平台/镜像仓库的最新版本；
// 落库 image_tag 恒为空，列表展示回退清单里的注册版本。
package service

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// setupImageTagSyncEnv 为需要应用表的用例准备独立 SQLite（live 用例复用）。
func setupImageTagSyncEnv(t *testing.T) storeapprepo.Repo {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "image-tag.db")})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	store.SetDefault(db)
	if err = store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	t.Cleanup(func() {
		store.SetDefault(nil)
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	return *storeapprepo.New()
}

// TestSyncRepoDoesNotQueryAppVersionTags 同步只消费仓库内 index.toml 与
// apps/*.toml：即使应用声明了镜像仓库，也不发起版本查询；历史 image_tag
// 随同步清空，展示回退清单注册版本。
func TestSyncRepoDoesNotQueryAppVersionTags(t *testing.T) {
	newStoreTestEnv(t)

	var calls atomic.Int32
	original := storeVersionTagFetcher
	storeVersionTagFetcher = func(*storedata.App, *StoreAppSpec, string) (*StoreRepoTagsResult, error) {
		calls.Add(1)
		return &StoreRepoTagsResult{Tags: []StoreRepoTag{{Name: `v9.9.9`}}}, nil
	}
	t.Cleanup(func() { storeVersionTagFetcher = original })

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, `apps`), 0o750); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	index := "schema = \"gopanel.store/v1\"\nname = \"测试商店\"\n" +
		"[[apps]]\nident = \"demo\"\nname = \"Demo\"\nfile = \"apps/demo.toml\"\n"
	appTOM := "schema = \"gopanel.store/v1\"\nident = \"demo\"\nname = \"Demo\"\n" +
		"version = \"2.0.0\"\ntype = \"docker\"\n" +
		"[[channels]]\nname = \"stable\"\nimage = \"docker.cnb.cool/owner/demo:2.0.0\"\ndefault = true\n"
	if err := os.WriteFile(filepath.Join(dir, storeIndexFile), []byte(index), 0o644); err != nil {
		t.Fatalf("写索引失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, `apps`, `demo.toml`), []byte(appTOM), 0o644); err != nil {
		t.Fatalf("写应用描述失败: %v", err)
	}

	repo := &storedata.Repo{Name: `本地测试商店`, URL: dir, Enabled: `1`}
	repo.ApplyDefaults()
	if _, err := (&StoreService{}).SyncRepo(repo); err != nil {
		t.Fatalf("首次同步失败: %v", err)
	}
	// 模拟历史同步遗留的 image_tag，验证再次同步会清掉而不是继续展示旧值。
	if err := storeapprepo.New().UpdateImageTag(repo.Key, `demo`, `v9.9.9`); err != nil {
		t.Fatalf("预置 image_tag 失败: %v", err)
	}

	if _, err := (&StoreService{}).SyncRepo(repo); err != nil {
		t.Fatalf("再次同步失败: %v", err)
	}
	if got := calls.Load(); got != 0 {
		t.Fatalf("同步不应查询应用版本，实际调用 %d 次", got)
	}

	ident := `demo`
	app, err := storeapprepo.New().GetBy(&storedata.AppQueryRequest{RepoKey: &repo.Key, Ident: &ident})
	if err != nil {
		t.Fatalf("查询应用失败: %v", err)
	}
	if app.ImageTag != `` {
		t.Fatalf("image_tag 应清空，实际 %q", app.ImageTag)
	}
	if app.Version != `2.0.0` {
		t.Fatalf("展示版本应取清单注册版本，实际 %q", app.Version)
	}
}

// TestSyncRepoAppFailureDoesNotBlockOthers 单个应用描述损坏时只跳过该应用，
// 其余应用照常并发拉取并落库，整次同步仍视为成功。
func TestSyncRepoAppFailureDoesNotBlockOthers(t *testing.T) {
	newStoreTestEnv(t)

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, `apps`), 0o750); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	index := "schema = \"gopanel.store/v1\"\nname = \"测试商店\"\n" +
		"[[apps]]\nident = \"good\"\nname = \"Good\"\nfile = \"apps/good.toml\"\n" +
		"[[apps]]\nident = \"broken\"\nname = \"Broken\"\nfile = \"apps/broken.toml\"\n"
	good := "schema = \"gopanel.store/v1\"\nident = \"good\"\nname = \"Good\"\n" +
		"version = \"1.2.3\"\ntype = \"docker\"\n" +
		"[[channels]]\nname = \"stable\"\nimage = \"docker.cnb.cool/owner/good:1.2.3\"\ndefault = true\n"
	if err := os.WriteFile(filepath.Join(dir, storeIndexFile), []byte(index), 0o644); err != nil {
		t.Fatalf("写索引失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, `apps`, `good.toml`), []byte(good), 0o644); err != nil {
		t.Fatalf("写正常应用失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, `apps`, `broken.toml`), []byte("schema = ["), 0o644); err != nil {
		t.Fatalf("写损坏应用失败: %v", err)
	}

	repo := &storedata.Repo{Name: `本地测试商店`, URL: dir, Enabled: `1`}
	repo.ApplyDefaults()
	synced, err := (&StoreService{}).SyncRepo(repo)
	if err != nil {
		t.Fatalf("单应用损坏不应让整次同步失败: %v", err)
	}
	if synced != 1 {
		t.Fatalf("应只同步成功 1 个应用，实际 %d", synced)
	}
	ident := `good`
	app, err := storeapprepo.New().GetBy(&storedata.AppQueryRequest{RepoKey: &repo.Key, Ident: &ident})
	if err != nil || app == nil {
		t.Fatalf("正常应用应已落库: app=%v err=%v", app, err)
	}
	if app.Version != `1.2.3` {
		t.Fatalf("正常应用版本异常: %q", app.Version)
	}
}
