package sshfsmount

import (
	"path/filepath"
	"testing"

	sshfsdata "cnb.cool/liumou178/GoPanel/internal/model/sshfs"

	"cnb.cool/liumou178/GoPanel/internal/config"
	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "sshfsmount.db")})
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

func TestMountRepo(t *testing.T) {
	newTestEnv(t)
	repo := New()

	m1 := &sshfsdata.Mount{Name: "media", Host: "10.0.0.2", RemoteDir: "/srv/media", MountPoint: "/mnt/media", Enabled: true}
	m2 := &sshfsdata.Mount{Name: "backup", Host: "10.0.0.3", RemoteDir: "/srv/backup", MountPoint: "/mnt/backup", Enabled: false}
	for _, m := range []*sshfsdata.Mount{m1, m2} {
		if err := repo.Create(m); err != nil {
			t.Fatalf("创建失败: %v", err)
		}
		if m.Id == 0 || m.Created == 0 || m.Updated == 0 {
			t.Fatalf("Create 未重置主键/未回填时间戳: %+v", m)
		}
	}

	// Get / 不存在
	got, err := repo.Get(m1.Id)
	if err != nil || got.MountPoint != "/mnt/media" {
		t.Fatalf("Get 异常: %v %+v", err, got)
	}
	if _, err := repo.Get(9999); err != berrors.ErrNotFound {
		t.Fatalf("不存在的 ID 应返回 ErrNotFound, got %v", err)
	}

	// List
	if rows, err := repo.List(); err != nil || len(rows) != 2 {
		t.Fatalf("List 异常: %d %v", len(rows), err)
	}

	// UpdateStatus
	if err := repo.UpdateStatus(m1.Id, StatusUpdate{Status: sshfsdata.StatusMounted, Reason: "ok", CheckedAt: 1000, MountedAt: 1000}); err != nil {
		t.Fatalf("UpdateStatus 失败: %v", err)
	}
	got, _ = repo.Get(m1.Id)
	if got.Status != sshfsdata.StatusMounted || got.Reason != "ok" || got.CheckedAt != 1000 || got.MountedAt != 1000 {
		t.Fatalf("UpdateStatus 未生效: %+v", got)
	}

	// Update
	m1.AutoMount = true
	if err := repo.Update(m1); err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	got, _ = repo.Get(m1.Id)
	if !got.AutoMount {
		t.Fatalf("更新未生效: %+v", got)
	}

	// Delete
	if err := repo.Delete(m2.Id); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if rows, _ := repo.List(); len(rows) != 1 {
		t.Fatalf("删除后应剩 1 条，实际 %d", len(rows))
	}
}
