package githubsite

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	githubsitedata "cnb.cool/liumou178/GoPanel/internal/model/githubsite"

	"cnb.cool/liumou178/GoPanel/internal/config"
	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: `sqlite`, Database: filepath.Join(t.TempDir(), `githubsite.db`)})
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

func TestRepoCRUDAndHealth(t *testing.T) {
	newTestEnv(t)
	repo := New()

	rows, err := repo.List()
	if err != nil || len(rows) != 0 {
		t.Fatalf(`初始列表应为空: %d %v`, len(rows), err)
	}

	a := &githubsitedata.Site{Name: `A`, Prefix: `https://a.example/`, Enabled: true, Online: githubsitedata.OnlineUnknown}
	if err := repo.Create(a); err != nil {
		t.Fatalf(`创建站点失败: %v`, err)
	}
	if a.Id == 0 || strings.Compare(a.Uuid, ``) == 0 || a.Created == 0 {
		t.Fatalf(`创建后未回填主键/UUID/时间: %+v`, a)
	}
	b := &githubsitedata.Site{Name: `B`, Prefix: `https://b.example/`, Enabled: false, Online: githubsitedata.OnlineUnknown}
	if err := repo.Create(b); err != nil {
		t.Fatalf(`创建第二个站点失败: %v`, err)
	}

	got, err := repo.GetByUuid(a.Uuid)
	if err != nil || strings.Compare(got.Name, `A`) != 0 {
		t.Fatalf(`按 UUID 查询失败: %v %+v`, err, got)
	}
	if _, err := repo.GetByUuid(`missing`); !errors.Is(err, berrors.ErrNotFound) {
		t.Fatalf(`未找到应返回 ErrNotFound，实际 %v`, err)
	}
	byPrefix, err := repo.GetByPrefix(a.Prefix)
	if err != nil || strings.Compare(byPrefix.Uuid, a.Uuid) != 0 {
		t.Fatalf(`按前缀查询失败: %v %+v`, err, byPrefix)
	}

	a.Name = `A2`
	a.Enabled = false
	if err := repo.Update(a); err != nil {
		t.Fatalf(`更新站点失败: %v`, err)
	}
	updated, err := repo.GetByUuid(a.Uuid)
	if err != nil || strings.Compare(updated.Name, `A2`) != 0 || updated.Enabled {
		t.Fatalf(`更新未生效: %v %+v`, err, updated)
	}

	if err := repo.UpdateHealth(a.Uuid, githubsitedata.OnlineOff, 123); err != nil {
		t.Fatalf(`更新健康状态失败: %v`, err)
	}
	updated, _ = repo.GetByUuid(a.Uuid)
	if strings.Compare(updated.Online, githubsitedata.OnlineOff) != 0 || updated.LastCheckAt != 123 {
		t.Fatalf(`健康状态未落库: %+v`, updated)
	}

	if n, err := repo.IncrFailCount(a.Uuid, 200); err != nil || n != 1 {
		t.Fatalf(`首次失败计数应为 1: %d %v`, n, err)
	}
	if n, err := repo.IncrFailCount(a.Uuid, 300); err != nil || n != 2 {
		t.Fatalf(`第二次失败计数应为 2: %d %v`, n, err)
	}
	updated, _ = repo.GetByUuid(a.Uuid)
	if updated.FailCount != 2 || updated.CooldownUntil != 300 {
		t.Fatalf(`失败计数或冷却时间未落库: %+v`, updated)
	}

	if err := repo.ResetHealth(a.Uuid, githubsitedata.OnlineOn, 456); err != nil {
		t.Fatalf(`重置健康状态失败: %v`, err)
	}
	updated, _ = repo.GetByUuid(a.Uuid)
	if updated.FailCount != 0 || updated.CooldownUntil != 0 ||
		strings.Compare(updated.Online, githubsitedata.OnlineOn) != 0 || updated.LastCheckAt != 456 {
		t.Fatalf(`重置健康状态未生效: %+v`, updated)
	}

	rows, err = repo.List()
	if err != nil || len(rows) != 2 || strings.Compare(rows[0].Uuid, a.Uuid) != 0 || strings.Compare(rows[1].Uuid, b.Uuid) != 0 {
		t.Fatalf(`列表顺序或数量错误: %d %v`, len(rows), err)
	}

	if err := repo.Delete(b.Uuid); err != nil {
		t.Fatalf(`删除站点失败: %v`, err)
	}
	if _, err := repo.GetByUuid(b.Uuid); !errors.Is(err, berrors.ErrNotFound) {
		t.Fatalf(`删除后应不存在，实际 %v`, err)
	}
	if _, err := repo.GetByPrefix(`https://missing.example/`); !errors.Is(err, berrors.ErrNotFound) {
		t.Fatalf(`不存在的前缀应返回 ErrNotFound，实际 %v`, err)
	}
}
