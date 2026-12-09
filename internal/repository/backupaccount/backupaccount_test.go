package backupaccount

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
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "backupaccount.db")})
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

func TestBackupAccountCRUD(t *testing.T) {
	newTestEnv(t)
	repo := New()

	local := &backupdata.BackupAccount{Name: "local", Type: backupdata.AccountTypeLocal, Enabled: true}
	s3 := &backupdata.BackupAccount{Name: "minio", Type: backupdata.AccountTypeS3, Endpoint: "minio.local:9000", Bucket: "bk", Enabled: true}
	disabled := &backupdata.BackupAccount{Name: "off", Type: backupdata.AccountTypeS3, Enabled: false}
	for _, m := range []*backupdata.BackupAccount{local, s3, disabled} {
		if err := repo.Create(m); err != nil {
			t.Fatalf("创建失败: %v", err)
		}
		if m.Id == 0 || m.Created == 0 || m.Updated == 0 {
			t.Fatalf("Create 未回填主键/时间戳: %+v", m)
		}
	}
	// enabled 列带 default:true，且 Save 跳过零值 bool：直接 UPDATE 造停用数据
	dbx, err := store.GetDB()
	if err != nil {
		t.Fatalf("取库失败: %v", err)
	}
	if err := dbx.Model(&backupdata.BackupAccount{}).Where(`id = ?`, disabled.Id).Update(`enabled`, false).Error; err != nil {
		t.Fatalf("置停用失败: %v", err)
	}

	// 按 ID / 名称查询
	got, err := repo.GetBy(local.Id)
	if err != nil || strings.Compare(got.Name, "local") != 0 {
		t.Fatalf("GetBy 异常: %v %+v", err, got)
	}
	byName, err := repo.GetByName("minio")
	if err != nil || strings.Compare(byName.Endpoint, "minio.local:9000") != 0 {
		t.Fatalf("GetByName 异常: %v %+v", err, byName)
	}
	if _, err := repo.GetBy(9999); err != berrors.ErrNotFound {
		t.Fatalf("不存在的 ID 应返回 ErrNotFound, got %v", err)
	}
	if _, err := repo.GetByName("none"); err != berrors.ErrNotFound {
		t.Fatalf("不存在的名称应返回 ErrNotFound, got %v", err)
	}

	// Update
	local.Remark = "builtin"
	if err := repo.Update(local); err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	updated, _ := repo.GetBy(local.Id)
	if strings.Compare(updated.Remark, "builtin") != 0 {
		t.Fatalf("更新未生效: %+v", updated)
	}

	// List：类型筛选 / 启用状态筛选 / nil 查询
	enabled := true
	if rows, err := repo.List(nil); err != nil || len(rows) != 3 {
		t.Fatalf("nil 查询应返回全部: %d %v", len(rows), err)
	}
	if rows, err := repo.List(&backupdata.AccountQuery{Type: backupdata.AccountTypeS3}); err != nil || len(rows) != 2 {
		t.Fatalf("按类型筛选异常: %d %v", len(rows), err)
	}
	if rows, err := repo.List(&backupdata.AccountQuery{Enabled: &enabled}); err != nil || len(rows) != 2 {
		t.Fatalf("按启用筛选异常: %d %v", len(rows), err)
	}

	// ListEnabled：全部 / 按 ID 集合
	if rows, err := repo.ListEnabled(nil); err != nil || len(rows) != 2 {
		t.Fatalf("ListEnabled 全量异常: %d %v", len(rows), err)
	}
	if rows, err := repo.ListEnabled([]uint{local.Id, disabled.Id}); err != nil || len(rows) != 1 || rows[0].Id != local.Id {
		t.Fatalf("ListEnabled 按 ID 异常: %d %v", len(rows), err)
	}

	// CountByType
	if n, err := repo.CountByType(backupdata.AccountTypeS3); err != nil || n != 2 {
		t.Fatalf("CountByType(S3) 异常: %d %v", n, err)
	}
	if n, err := repo.CountByType(""); err != nil || n != 3 {
		t.Fatalf("CountByType(空) 异常: %d %v", n, err)
	}

	// Delete
	if err := repo.Delete(disabled.Id); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if n, _ := repo.CountByType(""); n != 2 {
		t.Fatalf("删除后应剩 2 条，实际 %d", n)
	}
}
