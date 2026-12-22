package task

import (
	"path/filepath"
	"strings"
	"testing"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	"cnb.cool/liumou178/GoPanel/internal/config"
	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "task.db")})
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

func TestTaskRepo(t *testing.T) {
	newTestEnv(t)
	repo := New()

	rows := []*taskdata.Task{
		{Id: "t-1", Type: taskdata.TypeApp, Operate: taskdata.OperateInstall, ResourceUuid: "res-1", Name: "安装 [nginx]", Status: taskdata.StatusSuccess, Logs: "done", Commands: "apt install nginx"},
		{Id: "t-2", Type: taskdata.TypeApp, Operate: taskdata.OperateInstall, ResourceUuid: "res-1", Name: "安装 [redis]", Status: taskdata.StatusRunning},
		{Id: "t-3", Type: taskdata.TypeUpgrade, Operate: taskdata.OperateUpgrade, ResourceUuid: "res-2", Name: "升级面板", Status: taskdata.StatusFailed, ErrorMsg: "下载失败"},
	}
	for _, m := range rows {
		if err := repo.Create(m); err != nil {
			t.Fatalf("创建失败: %v", err)
		}
		if m.Created == 0 || m.Updated == 0 {
			t.Fatalf("Create 未回填时间戳: %+v", m)
		}
	}

	// GetBy / 不存在
	got, err := repo.GetBy("t-1")
	if err != nil || strings.Compare(got.Name, "安装 [nginx]") != 0 || strings.Compare(got.Logs, "done") != 0 {
		t.Fatalf("GetBy 异常: %v %+v", err, got)
	}
	if _, err := repo.GetBy("none"); err != berrors.ErrNotFound {
		t.Fatalf("不存在的任务应返回 ErrNotFound, got %v", err)
	}

	// List：分页与总数
	found, total, err := repo.List(&taskdata.QueryRequest{Page: 1, Size: 2})
	if err != nil || len(found) != 2 || total != 3 {
		t.Fatalf("List 分页异常: %d/%d %v", len(found), total, err)
	}
	// 列表不含日志与命令正文
	if strings.Compare(found[0].Logs, "") != 0 || strings.Compare(found[0].Commands, "") != 0 {
		t.Fatalf("列表不应返回 logs/commands 正文")
	}

	// nil 查询：按默认分页返回全部
	if rows, total, err := repo.List(nil); err != nil || total != 3 || len(rows) != 3 {
		t.Fatalf("nil 查询应返回全部: %d/%d %v", len(rows), total, err)
	}

	// 过滤条件
	if _, total, err := repo.List(&taskdata.QueryRequest{Page: 1, Size: 10, Type: taskdata.TypeApp}); err != nil || total != 2 {
		t.Fatalf("按分组筛选异常: %d %v", total, err)
	}
	if _, total, err := repo.List(&taskdata.QueryRequest{Page: 1, Size: 10, Status: taskdata.StatusRunning}); err != nil || total != 1 {
		t.Fatalf("按状态筛选异常: %d %v", total, err)
	}
	if _, total, err := repo.List(&taskdata.QueryRequest{Page: 1, Size: 10, Id: "t-2"}); err != nil || total != 1 {
		t.Fatalf("按 ID 筛选异常: %d %v", total, err)
	}
	if _, total, err := repo.List(&taskdata.QueryRequest{Page: 1, Size: 10, Keyword: "nginx"}); err != nil || total != 1 {
		t.Fatalf("关键字筛选异常: %d %v", total, err)
	}

	// CountRunning / HasRunningByResource
	if n, err := repo.CountRunning(); err != nil || n != 1 {
		t.Fatalf("CountRunning 异常: %d %v", n, err)
	}
	if running, err := repo.HasRunningByResource(taskdata.TypeApp, "res-1"); err != nil || !running {
		t.Fatalf("HasRunningByResource 应为 true: %v %v", running, err)
	}
	if running, err := repo.HasRunningByResource(taskdata.TypeUpgrade, "res-2"); err != nil || running {
		t.Fatalf("HasRunningByResource 应为 false: %v %v", running, err)
	}
	// GetRunningByResource：返回资源当前运行中的任务，不存在返回 nil
	runningTask, err := repo.GetRunningByResource(taskdata.TypeApp, "res-1")
	if err != nil || runningTask == nil || strings.Compare(runningTask.Id, "t-2") != 0 {
		t.Fatalf("GetRunningByResource 应返回 t-2: %+v %v", runningTask, err)
	}
	if none, err := repo.GetRunningByResource(taskdata.TypeApp, "missing"); err != nil || none != nil {
		t.Fatalf("无运行任务应返回 nil: %+v %v", none, err)
	}
	if none, err := repo.GetRunningByResource(taskdata.TypeApp, "  "); err != nil || none != nil {
		t.Fatalf("空资源键应返回 nil: %+v %v", none, err)
	}

	// MarkRunningFailed
	if n, err := repo.MarkRunningFailed("面板重启"); err != nil || n != 1 {
		t.Fatalf("MarkRunningFailed 异常: %d %v", n, err)
	}
	got, _ = repo.GetBy("t-2")
	if strings.Compare(got.Status, taskdata.StatusFailed) != 0 || strings.Compare(got.ErrorMsg, "面板重启") != 0 {
		t.Fatalf("MarkRunningFailed 未生效: %+v", got)
	}

	// Update / Delete
	got.Progress = 100
	if err := repo.Update(got); err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	if err := repo.Delete("t-3"); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if _, total, err := repo.List(&taskdata.QueryRequest{Page: 1, Size: 10}); err != nil || total != 2 {
		t.Fatalf("删除后应剩 2 条: %d %v", total, err)
	}
}
