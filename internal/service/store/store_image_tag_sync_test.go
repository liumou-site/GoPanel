// store_image_tag_sync_test.go 同步阶段持久化实际镜像 tag：成功落库 / 失败清空回退。
package service

import (
	"errors"
	"path/filepath"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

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

func imageTagSyncSpec() *StoreAppSpec {
	return &StoreAppSpec{
		Ident:    `ddns-go`,
		Channels: []StoreChannel{{Name: StoreChannelStable, Image: `docker.cnb.cool/owner/ddns-go/server:${STORE_IMAGE_TAG}`, Default: true}},
	}
}

func imageTagSyncApp(t *testing.T, repo storeapprepo.Repo) {
	t.Helper()
	if err := repo.Upsert(&storedata.App{
		RepoKey: `official`, Ident: `ddns-go`, Name: `DDNS-Go`, Version: `3.5.0`,
	}); err != nil {
		t.Fatalf("写入应用失败: %v", err)
	}
}

func getImageTag(t *testing.T, repo storeapprepo.Repo) string {
	t.Helper()
	repoKey, ident := `official`, `ddns-go`
	app, err := repo.GetBy(&storedata.AppQueryRequest{
		RepoKey: &repoKey, Ident: &ident,
	})
	if err != nil {
		t.Fatalf("读取应用失败: %v", err)
	}
	return app.ImageTag
}

// TestRefreshStoreImageTagPersistsLatest 查询成功：最新实际镜像 tag 落库。
func TestRefreshStoreImageTagPersistsLatest(t *testing.T) {
	repo := setupImageTagSyncEnv(t)
	imageTagSyncApp(t, repo)
	original := storeVersionTagFetcher
	storeVersionTagFetcher = func(*storedata.App, *StoreAppSpec) (*StoreRepoTagsResult, error) {
		return &StoreRepoTagsResult{Platform: `cnb`, Source: storeTagSourceRegistry,
			Tags: []StoreRepoTag{{Name: `v2.0.0`}, {Name: `v1.9.0`}}}, nil
	}
	t.Cleanup(func() { storeVersionTagFetcher = original })

	(&StoreService{}).refreshStoreImageTag(`official`, imageTagSyncSpec())
	if got := getImageTag(t, repo); got != `v2.0.0` {
		t.Fatalf("应落库最新实际镜像 tag，实际 %q", got)
	}
}

// TestRefreshStoreImageTagClearsOnFailure 查询失败：清空 image_tag，展示回退注册版本。
func TestRefreshStoreImageTagClearsOnFailure(t *testing.T) {
	repo := setupImageTagSyncEnv(t)
	imageTagSyncApp(t, repo)
	if err := repo.UpdateImageTag(`official`, `ddns-go`, `v1.9.0`); err != nil {
		t.Fatalf("预置旧 tag 失败: %v", err)
	}
	original := storeVersionTagFetcher
	storeVersionTagFetcher = func(*storedata.App, *StoreAppSpec) (*StoreRepoTagsResult, error) {
		return nil, errors.New(`未配置 CNB 访问令牌`)
	}
	t.Cleanup(func() { storeVersionTagFetcher = original })

	(&StoreService{}).refreshStoreImageTag(`official`, imageTagSyncSpec())
	if got := getImageTag(t, repo); got != `` {
		t.Fatalf("查询失败应清空 image_tag 以回退注册版本，实际 %q", got)
	}
}

// TestRefreshStoreImageTagSkipsNonCNB 非 CNB 制品库镜像不做处理（fetcher 不应被调用）。
func TestRefreshStoreImageTagSkipsNonCNB(t *testing.T) {
	repo := setupImageTagSyncEnv(t)
	imageTagSyncApp(t, repo)
	original := storeVersionTagFetcher
	storeVersionTagFetcher = func(*storedata.App, *StoreAppSpec) (*StoreRepoTagsResult, error) {
		t.Fatal("非制品库镜像不应触发版本查询")
		return nil, nil
	}
	t.Cleanup(func() { storeVersionTagFetcher = original })

	nonCNB := &StoreAppSpec{
		Ident:    `ddns-go`,
		Channels: []StoreChannel{{Name: StoreChannelStable, Image: `docker.io/library/nginx:${STORE_IMAGE_TAG}`, Default: true}},
	}
	(&StoreService{}).refreshStoreImageTag(`official`, nonCNB)
	if got := getImageTag(t, repo); got != `` {
		t.Fatalf("非 CNB 镜像不应写入 image_tag，实际 %q", got)
	}
}
