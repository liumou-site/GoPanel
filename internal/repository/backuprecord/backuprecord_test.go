package backuprecord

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
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "backuprecord.db")})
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

func TestBackupRecordCRUD(t *testing.T) {
	newTestEnv(t)
	repo := New()

	rows := []*backupdata.BackupRecord{
		{PlanId: 1, Trigger: backupdata.TriggerPlan, TargetType: backupdata.TargetApp, TargetName: "nginx", FileName: "nginx.tar.gz", Status: backupdata.StatusSuccess, Size: 1024, Manifest: "{}"},
		{PlanId: 1, Trigger: backupdata.TriggerPlan, TargetType: backupdata.TargetApp, TargetName: "nginx", FileName: "nginx-2.tar.gz", Status: backupdata.StatusRunning},
		{Trigger: backupdata.TriggerManual, TargetType: backupdata.TargetDirectory, TargetName: "/var/www", FileName: "www.tar.gz", Status: backupdata.StatusFailed, Message: "权限不足"},
	}
	for _, m := range rows {
		if err := repo.Create(m); err != nil {
			t.Fatalf("创建失败: %v", err)
		}
		if m.Id == 0 || m.Created == 0 {
			t.Fatalf("Create 未回填主键/时间戳: %+v", m)
		}
	}

	// GetBy / 不存在
	got, err := repo.GetBy(rows[0].Id)
	if err != nil || strings.Compare(got.TargetName, "nginx") != 0 {
		t.Fatalf("GetBy 异常: %v %+v", err, got)
	}
	if _, err := repo.GetBy(9999); err != berrors.ErrNotFound {
		t.Fatalf("不存在的 ID 应返回 ErrNotFound, got %v", err)
	}

	// List：分页与总数
	q := &backupdata.RecordQuery{Page: 1, Size: 2}
	found, total, err := repo.List(q)
	if err != nil || len(found) != 2 || total != 3 {
		t.Fatalf("List 分页异常: rows=%d total=%d err=%v", len(found), total, err)
	}
	// 列表不返回 manifest 正文
	if strings.Compare(found[0].Manifest, "") != 0 {
		t.Fatalf("列表不应返回 manifest 正文")
	}

	// nil 查询：按默认分页返回全部
	if rows, n, err := repo.List(nil); err != nil || n != 3 || len(rows) != 3 {
		t.Fatalf("nil 查询应返回全部: %d/%d %v", len(rows), n, err)
	}

	// 各过滤条件
	if rows, n, err := repo.List(&backupdata.RecordQuery{Page: 1, Size: 10, TargetType: backupdata.TargetApp}); err != nil || n != 2 || len(rows) != 2 {
		t.Fatalf("按目标类型筛选异常: %d/%d %v", len(rows), n, err)
	}
	if rows, n, err := repo.List(&backupdata.RecordQuery{Page: 1, Size: 10, Status: backupdata.StatusSuccess}); err != nil || n != 1 {
		t.Fatalf("按状态筛选异常: %d/%d %v", len(rows), n, err)
	}
	if _, n, err := repo.List(&backupdata.RecordQuery{Page: 1, Size: 10, Trigger: backupdata.TriggerPlan}); err != nil || n != 2 {
		t.Fatalf("按触发方式筛选异常: %d %v", n, err)
	}
	if _, n, err := repo.List(&backupdata.RecordQuery{Page: 1, Size: 10, PlanId: 1}); err != nil || n != 2 {
		t.Fatalf("按计划筛选异常: %d %v", n, err)
	}
	if rows, n, err := repo.List(&backupdata.RecordQuery{Page: 1, Size: 10, Keyword: "nginx"}); err != nil || n != 2 {
		t.Fatalf("关键字筛选异常: %d/%d %v", len(rows), n, err)
	}

	// ListByTarget
	history, err := repo.ListByTarget(1, backupdata.TargetApp, "nginx")
	if err != nil || len(history) != 2 {
		t.Fatalf("ListByTarget 异常: %d %v", len(history), err)
	}

	// HasRunningByTarget
	running, err := repo.HasRunningByTarget(backupdata.TargetApp, "nginx")
	if err != nil || !running {
		t.Fatalf("HasRunningByTarget 应为 true: %v %v", running, err)
	}
	running, err = repo.HasRunningByTarget(backupdata.TargetDirectory, "/var/www")
	if err != nil || running {
		t.Fatalf("HasRunningByTarget 应为 false: %v %v", running, err)
	}

	// MarkRunningFailed：waiting/running 一并置为 failed
	waiting := &backupdata.BackupRecord{TargetType: backupdata.TargetApp, TargetName: "redis", Status: backupdata.StatusWaiting}
	if err := repo.Create(waiting); err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	if err := repo.MarkRunningFailed("面板重启"); err != nil {
		t.Fatalf("MarkRunningFailed 失败: %v", err)
	}
	marked, _ := repo.GetBy(waiting.Id)
	if strings.Compare(marked.Status, backupdata.StatusFailed) != 0 || strings.Compare(marked.Message, "面板重启") != 0 {
		t.Fatalf("MarkRunningFailed 未生效: %+v", marked)
	}
	running, _ = repo.HasRunningByTarget(backupdata.TargetApp, "nginx")
	if running {
		t.Fatalf("恢复后不应再有 running 记录")
	}

	// Stats
	stats, err := repo.Stats()
	if err != nil {
		t.Fatalf("Stats 失败: %v", err)
	}
	if stats.Total != 4 || stats.Success != 1 || stats.Failed != 3 || stats.TotalSize != 1024 || stats.LastBackupAt == 0 {
		t.Fatalf("Stats 结果异常: %+v", stats)
	}

	// Update / Delete
	got.Size = 2048
	if err := repo.Update(got); err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	if err := repo.Delete(rows[1].Id); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	_, total, err = repo.List(&backupdata.RecordQuery{Page: 1, Size: 10})
	if err != nil || total != 3 {
		t.Fatalf("删除后应剩 3 条: %d %v", total, err)
	}
}
