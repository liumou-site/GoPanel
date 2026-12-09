package backupplan

import (
	"path/filepath"
	"strings"
	"testing"

	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"

	"cnb.cool/liumou178/GoPanel/internal/config"
	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "backupplan.db")})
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

func TestBackupPlanCRUD(t *testing.T) {
	newTestEnv(t)
	repo := New()

	on := &backupdata.BackupPlan{Name: "daily", TargetType: backupdata.TargetApp, Spec: "0 3 * * *", Enabled: true}
	off := &backupdata.BackupPlan{Name: "weekly", TargetType: backupdata.TargetDirectory, Spec: "0 4 * * 0", Enabled: false}
	for _, m := range []*backupdata.BackupPlan{on, off} {
		if err := repo.Create(m); err != nil {
			t.Fatalf("创建失败: %v", err)
		}
		if m.Id == 0 || m.Created == 0 {
			t.Fatalf("Create 未回填主键/时间戳: %+v", m)
		}
	}
	// enabled 列带 default:true，且 Save 跳过零值 bool：直接 UPDATE 造停用数据
	dbx, err := store.GetDB()
	if err != nil {
		t.Fatalf("取库失败: %v", err)
	}
	if err := dbx.Model(&backupdata.BackupPlan{}).Where(`id = ?`, off.Id).Update(`enabled`, false).Error; err != nil {
		t.Fatalf("置停用失败: %v", err)
	}

	// GetBy / 不存在
	got, err := repo.GetBy(on.Id)
	if err != nil || strings.Compare(got.Name, "daily") != 0 {
		t.Fatalf("GetBy 异常: %v %+v", err, got)
	}
	if _, err := repo.GetBy(9999); err != berrors.ErrNotFound {
		t.Fatalf("不存在的 ID 应返回 ErrNotFound, got %v", err)
	}

	// List / ListEnabled
	all, err := repo.List()
	if err != nil || len(all) != 2 {
		t.Fatalf("List 异常: %d %v", len(all), err)
	}
	enabled, err := repo.ListEnabled()
	if err != nil || len(enabled) != 1 || strings.Compare(enabled[0].Name, "daily") != 0 {
		t.Fatalf("ListEnabled 异常: %d %v", len(enabled), err)
	}

	// SetRunning / ClearRunning
	if err := repo.SetRunning(on.Id, true); err != nil {
		t.Fatalf("SetRunning 失败: %v", err)
	}
	got, _ = repo.GetBy(on.Id)
	if !got.Running {
		t.Fatalf("SetRunning 未生效")
	}
	if err := repo.ClearRunning(); err != nil {
		t.Fatalf("ClearRunning 失败: %v", err)
	}
	got, _ = repo.GetBy(on.Id)
	if got.Running {
		t.Fatalf("ClearRunning 未生效")
	}

	// UpdateRunState
	if err := repo.UpdateRunState(backupdata.UpdateRunStateParams{
		ID: on.Id, LastRunAt: 1000, Status: backupdata.StatusFailed, Message: "disk full", NextRunAt: 86400,
	}); err != nil {
		t.Fatalf("UpdateRunState 失败: %v", err)
	}
	got, _ = repo.GetBy(on.Id)
	if got.LastRunAt != 1000 || strings.Compare(got.LastStatus, backupdata.StatusFailed) != 0 || strings.Compare(got.LastMessage, "disk full") != 0 || got.NextRunAt != 86400 {
		t.Fatalf("UpdateRunState 未生效: %+v", got)
	}

	// Update / Delete
	on.Retention = 14
	if err := repo.Update(on); err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	got, _ = repo.GetBy(on.Id)
	if got.Retention != 14 {
		t.Fatalf("更新未生效: %+v", got)
	}
	if err := repo.Delete(off.Id); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	all, _ = repo.List()
	if len(all) != 1 {
		t.Fatalf("删除后应剩 1 条，实际 %d", len(all))
	}
}
