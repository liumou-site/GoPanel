// store_image_tag_sync_test.go 同步阶段持久化实际版本 tag：制品库镜像 tag 与
// 项目 Git tag 两个来源的成功落库 / 失败清空回退。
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
	storeVersionTagFetcher = func(*storedata.App, *StoreAppSpec, string) (*StoreRepoTagsResult, error) {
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
	storeVersionTagFetcher = func(*storedata.App, *StoreAppSpec, string) (*StoreRepoTagsResult, error) {
		return nil, errors.New(`未配置 CNB 访问令牌`)
	}
	t.Cleanup(func() { storeVersionTagFetcher = original })

	(&StoreService{}).refreshStoreImageTag(`official`, imageTagSyncSpec())
	if got := getImageTag(t, repo); got != `` {
		t.Fatalf("查询失败应清空 image_tag 以回退注册版本，实际 %q", got)
	}
}

// TestRefreshStoreImageTagSyncsDockerHubImage Docker 应用声明 Docker Hub 镜像时
// 同样按镜像标签同步（无需项目地址），与 CNB 制品库应用同口径。
func TestRefreshStoreImageTagSyncsDockerHubImage(t *testing.T) {
	repo := setupImageTagSyncEnv(t)
	imageTagSyncApp(t, repo)
	original := storeVersionTagFetcher
	storeVersionTagFetcher = func(*storedata.App, *StoreAppSpec, string) (*StoreRepoTagsResult, error) {
		return &StoreRepoTagsResult{Platform: `registry`, Source: storeTagSourceRegistry,
			Tags: []StoreRepoTag{{Name: `1.29.1`}, {Name: `latest`}}}, nil
	}
	t.Cleanup(func() { storeVersionTagFetcher = original })

	hub := &StoreAppSpec{
		Ident:    `ddns-go`,
		Channels: []StoreChannel{{Name: StoreChannelStable, Image: `docker.io/library/nginx:${STORE_IMAGE_TAG}`, Default: true}},
	}
	(&StoreService{}).refreshStoreImageTag(`official`, hub)
	if got := getImageTag(t, repo); got != `1.29.1` {
		t.Fatalf("Docker Hub 镜像应按镜像标签写入 image_tag，实际 %q", got)
	}
}

// TestRefreshStoreImageTagSkipsRepolessBinary 二进制应用且无可识别项目地址时
// 不做处理（fetcher 不应被调用）——声明了 GitHub / Gitee / CNB 项目地址的
// 二进制应用走 Git tag 同步，见 TestRefreshStoreImageTagSyncsGitTag。
func TestRefreshStoreImageTagSkipsRepolessBinary(t *testing.T) {
	repo := setupImageTagSyncEnv(t)
	imageTagSyncApp(t, repo)
	original := storeVersionTagFetcher
	storeVersionTagFetcher = func(*storedata.App, *StoreAppSpec, string) (*StoreRepoTagsResult, error) {
		t.Fatal("无项目地址的二进制应用不应触发版本查询")
		return nil, nil
	}
	t.Cleanup(func() { storeVersionTagFetcher = original })

	repoless := &StoreAppSpec{
		Ident: `ddns-go`,
		Type:  StoreTypeBinary,
	}
	(&StoreService{}).refreshStoreImageTag(`official`, repoless)
	if got := getImageTag(t, repo); got != `` {
		t.Fatalf("无项目地址的二进制应用不应写入 image_tag，实际 %q", got)
	}
}

// gitTagSyncSpec 声明了 GitHub 项目地址的非制品库应用（镜像走 Docker Hub）
func gitTagSyncSpec() *StoreAppSpec {
	return &StoreAppSpec{
		Ident:      `ddns-go`,
		Type:       StoreTypeBinary,
		Repository: `https://github.com/owner/ddns-go`,
		Channels:   []StoreChannel{{Name: StoreChannelStable, Image: `docker.io/owner/ddns-go:${STORE_IMAGE_TAG}`, Default: true}},
	}
}

// TestRefreshStoreImageTagSyncsGitTag GitHub 托管应用：项目 Git tag 的最新
// 版本形 tag 落库（dev / latest 等滚动标签不算版本），且取数时能拿到项目地址。
func TestRefreshStoreImageTagSyncsGitTag(t *testing.T) {
	repo := setupImageTagSyncEnv(t)
	imageTagSyncApp(t, repo)
	original := storeVersionTagFetcher
	storeVersionTagFetcher = func(app *storedata.App, _ *StoreAppSpec, _ string) (*StoreRepoTagsResult, error) {
		if app.Repository != `https://github.com/owner/ddns-go` {
			t.Fatalf("取数应携带应用项目地址，实际 repository=%q", app.Repository)
		}
		// 故意按乱序给出：选取应按「第一个版本形」而非列表首位
		return &StoreRepoTagsResult{Platform: `github`, Source: storeTagSourceGit,
			Tags: []StoreRepoTag{{Name: `dev`}, {Name: `v1.2.3`}, {Name: `v1.2.2`}}}, nil
	}
	t.Cleanup(func() { storeVersionTagFetcher = original })

	(&StoreService{}).refreshStoreImageTag(`official`, gitTagSyncSpec())
	if got := getImageTag(t, repo); got != `v1.2.3` {
		t.Fatalf("应落库最新的版本形 Git tag，实际 %q", got)
	}
}

// TestRefreshStoreImageTagGitTagNonVersionOnly 项目只有滚动标签（dev / latest）
// 等非版本形 tag 时不落库，展示回退注册版本。
func TestRefreshStoreImageTagGitTagNonVersionOnly(t *testing.T) {
	repo := setupImageTagSyncEnv(t)
	imageTagSyncApp(t, repo)
	original := storeVersionTagFetcher
	storeVersionTagFetcher = func(*storedata.App, *StoreAppSpec, string) (*StoreRepoTagsResult, error) {
		return &StoreRepoTagsResult{Platform: `github`, Source: storeTagSourceGit,
			Tags: []StoreRepoTag{{Name: `latest`}, {Name: `dev`}}}, nil
	}
	t.Cleanup(func() { storeVersionTagFetcher = original })

	(&StoreService{}).refreshStoreImageTag(`official`, gitTagSyncSpec())
	if got := getImageTag(t, repo); got != `` {
		t.Fatalf("无版本形 tag 不应写入 image_tag，实际 %q", got)
	}
}

// TestRefreshStoreImageTagGitTagClearsOnFailure GitHub 托管应用查询失败
// （如匿名限流）：清空 image_tag，展示回退注册版本——与制品库应用同口径。
func TestRefreshStoreImageTagGitTagClearsOnFailure(t *testing.T) {
	repo := setupImageTagSyncEnv(t)
	imageTagSyncApp(t, repo)
	if err := repo.UpdateImageTag(`official`, `ddns-go`, `v1.1.0`); err != nil {
		t.Fatalf("预置旧 tag 失败: %v", err)
	}
	original := storeVersionTagFetcher
	storeVersionTagFetcher = func(*storedata.App, *StoreAppSpec, string) (*StoreRepoTagsResult, error) {
		return nil, errors.New(`接口返回 HTTP 403`)
	}
	t.Cleanup(func() { storeVersionTagFetcher = original })

	(&StoreService{}).refreshStoreImageTag(`official`, gitTagSyncSpec())
	if got := getImageTag(t, repo); got != `` {
		t.Fatalf("查询失败应清空 image_tag 以回退注册版本，实际 %q", got)
	}
}
