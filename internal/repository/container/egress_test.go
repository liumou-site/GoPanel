package container

import (
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newEgressTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: `sqlite`, Database: filepath.Join(t.TempDir(), `egress.db`)})
	if err != nil {
		t.Fatalf(`打开数据库失败: %v`, err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
		store.SetDefault(nil)
	})
	store.SetDefault(db)
	if err := store.Migrate(db); err != nil {
		t.Fatalf(`迁移失败: %v`, err)
	}
}

func TestEgressRepoCRUD(t *testing.T) {
	newEgressTestEnv(t)
	repo := NewEgressRepo()
	row := &containerdata.EgressPolicy{
		Engine: `docker`, ContainerName: `web`, ContainerID: `cid-1`,
		RuleTag: `gopanel-egress:tag1`, IPv4: `172.17.0.2`,
	}
	if err := repo.Upsert(row); err != nil {
		t.Fatalf(`新增策略失败: %v`, err)
	}
	got, err := repo.Find(`docker`, `web`)
	if err != nil || got == nil {
		t.Fatalf(`查询策略失败: row=%+v err=%v`, got, err)
	}
	if got.ID != row.ID || strings.Compare(got.ContainerID, `cid-1`) != 0 {
		t.Fatalf(`新增策略字段异常: %+v`, got)
	}

	row.ContainerID = `cid-2`
	row.RuleTag = `gopanel-egress:tag2`
	if err := repo.Upsert(row); err != nil {
		t.Fatalf(`更新策略失败: %v`, err)
	}
	got, _ = repo.FindByContainerID(`cid-2`)
	if got == nil || strings.Compare(got.RuleTag, `gopanel-egress:tag2`) != 0 {
		t.Fatalf(`按容器 ID 查询更新结果失败: %+v`, got)
	}

	if err := repo.Rename(EgressRenameParams{
		Engine: `docker`, OldName: `web`, NewName: `web-new`,
		RuleTag: `gopanel-egress:tag3`, ContainerID: `cid-2`, IPv4: `172.17.0.3`,
	}); err != nil {
		t.Fatalf(`改名迁移策略失败: %v`, err)
	}
	if old, _ := repo.Find(`docker`, `web`); old != nil {
		t.Fatalf(`旧策略应已迁移: %+v`, old)
	}
	renamed, _ := repo.Find(`docker`, `web-new`)
	if renamed == nil || strings.Compare(renamed.RuleTag, `gopanel-egress:tag3`) != 0 || strings.Compare(renamed.IPv4, `172.17.0.3`) != 0 {
		t.Fatalf(`改名后策略字段异常: %+v`, renamed)
	}

	if err := repo.Delete(`docker`, `web-new`); err != nil {
		t.Fatalf(`删除策略失败: %v`, err)
	}
	if got, _ := repo.Find(`docker`, `web-new`); got != nil {
		t.Fatalf(`策略应已删除: %+v`, got)
	}
}
