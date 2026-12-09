package storeapptag

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	"cnb.cool/liumou178/GoPanel/internal/config"
	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: `sqlite`, Database: filepath.Join(t.TempDir(), `storeapptag.db`)})
	if err != nil {
		t.Fatalf(`打开数据库失败: %v`, err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)
	if err := store.Migrate(db); err != nil {
		t.Fatalf(`迁移失败: %v`, err)
	}
}

func strPtr(s string) *string { return &s }

func TestRepoUpsertAndQuery(t *testing.T) {
	newTestEnv(t)
	repo := New()

	first := &storedata.AppTag{
		RepoKey: `repo1`, Ident: `app1`, Type: `docker`, SpecHash: `old`,
		Tags: `[]`, TagCount: 0, SyncedAt: 10, AttemptAt: 11,
	}
	if err := repo.Upsert(first); err != nil {
		t.Fatalf(`首次写入快照失败: %v`, err)
	}
	if first.Id == 0 || first.Created == 0 || first.Updated == 0 {
		t.Fatalf(`写入后未回填主键或时间: %+v`, first)
	}

	second := &storedata.AppTag{
		RepoKey: `repo1`, Ident: `app1`, Type: `docker`, SpecHash: `new`,
		Platform: `github`, Source: `git`, Tags: "[\"v1.0.0\"]", TagCount: 1,
		Warning: `上次同步失败`, SyncedAt: 20, AttemptAt: 21,
	}
	if err := repo.Upsert(second); err != nil {
		t.Fatalf(`幂等写入快照失败: %v`, err)
	}

	got, err := repo.GetBy(&storedata.AppTagQueryRequest{
		RepoKey: strPtr(`repo1`), Ident: strPtr(`app1`), Type: strPtr(`docker`),
	})
	if err != nil || got.TagCount != 1 || strings.Compare(got.Tags, "[\"v1.0.0\"]") != 0 || strings.Compare(got.Warning, `上次同步失败`) != 0 {
		t.Fatalf(`UPSERT 未更新字段: %v %+v`, err, got)
	}
	if strings.Compare(got.SpecHash, `new`) != 0 || strings.Compare(got.Platform, `github`) != 0 || strings.Compare(got.Source, `git`) != 0 || got.SyncedAt != 20 {
		t.Fatalf(`UPSERT 未更新元数据: %+v`, got)
	}

	if _, err := repo.GetBy(&storedata.AppTagQueryRequest{
		RepoKey: strPtr(`repo1`), Ident: strPtr(`app1`), Type: strPtr(`binary`),
	}); !errors.Is(err, berrors.ErrNotFound) {
		t.Fatalf(`未命中应返回 ErrNotFound，实际 %v`, err)
	}

	rows, err := repo.ListAll()
	if err != nil || len(rows) != 1 {
		t.Fatalf(`快照数量应为 1: %d %v`, len(rows), err)
	}

	// 空字符串指针不应成为过滤条件。
	got, err = repo.GetBy(&storedata.AppTagQueryRequest{RepoKey: strPtr(``), Ident: strPtr(``), Type: strPtr(``)})
	if err != nil || strings.Compare(got.Ident, `app1`) != 0 {
		t.Fatalf(`空条件不应参与过滤: %v %+v`, err, got)
	}
}

func TestRepoDelete(t *testing.T) {
	newTestEnv(t)
	repo := New()

	seeds := []*storedata.AppTag{
		{RepoKey: `repo1`, Ident: `app1`, Type: `docker`, Created: 1},
		{RepoKey: `repo1`, Ident: `app2`, Type: `binary`, Created: 2},
		{RepoKey: `repo2`, Ident: `app3`, Type: `docker`, Created: 3},
	}
	for _, seed := range seeds {
		if err := repo.Upsert(seed); err != nil {
			t.Fatalf(`播种快照失败: %v`, err)
		}
	}

	if err := repo.DeleteByKey(`repo1`, `app1`); err != nil {
		t.Fatalf(`按应用删除失败: %v`, err)
	}
	if _, err := repo.GetBy(&storedata.AppTagQueryRequest{
		RepoKey: strPtr(`repo1`), Ident: strPtr(`app1`), Type: strPtr(`docker`),
	}); !errors.Is(err, berrors.ErrNotFound) {
		t.Fatalf(`删除后应不存在，实际 %v`, err)
	}

	if err := repo.DeleteByRepoKeyExcept(`repo1`, []string{`app2`}); err != nil {
		t.Fatalf(`保留指定应用删除失败: %v`, err)
	}
	rows, err := repo.ListAll()
	if err != nil || len(rows) != 2 {
		t.Fatalf(`repo1 仅应保留 app2，且 repo2 不受影响: %d %v`, len(rows), err)
	}

	if err := repo.DeleteByRepoKeyExcept(`repo1`, nil); err != nil {
		t.Fatalf(`清空仓库源失败: %v`, err)
	}
	rows, err = repo.ListAll()
	if err != nil || len(rows) != 1 || strings.Compare(rows[0].Ident, `app3`) != 0 {
		t.Fatalf(`repo1 应已清空且保留 repo2: %d %v`, len(rows), err)
	}

	if err := repo.DeleteByRepoKey(`repo2`); err != nil {
		t.Fatalf(`按仓库源删除失败: %v`, err)
	}
	rows, err = repo.ListAll()
	if err != nil || len(rows) != 0 {
		t.Fatalf(`所有快照应已清空: %d %v`, len(rows), err)
	}
}
