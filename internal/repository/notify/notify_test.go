package notify

import (
	"path/filepath"
	"testing"

	notifydata "cnb.cool/liumou178/GoPanel/internal/model/notify"

	"cnb.cool/liumou178/GoPanel/internal/config"
	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "notify.db")})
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

func TestNotifyRepo(t *testing.T) {
	newTestEnv(t)
	repo := New()

	if !repo.Ready() {
		t.Fatalf("Ready 应为 true")
	}

	rows := []*notifydata.Message{
		{Level: notifydata.LevelInfo, Title: "发现新版本", Content: "v1.2.3", CreatedAt: 100},
		{Level: notifydata.LevelError, Title: "下载失败", CreatedAt: 200},
		{Level: notifydata.LevelWarn, Title: "校验降级", CreatedAt: 300, Read: true},
	}
	for _, m := range rows {
		if err := repo.Create(m); err != nil {
			t.Fatalf("写入失败: %v", err)
		}
		if m.ID == 0 {
			t.Fatalf("Create 未回填主键")
		}
	}

	since, err := repo.ListSince(rows[1].ID, 0)
	if err != nil || len(since) != 1 || since[0].ID != rows[2].ID {
		t.Fatalf("ListSince 异常: %d %v", len(since), err)
	}
	limited, err := repo.ListSince(0, 2)
	if err != nil || len(limited) != 2 {
		t.Fatalf("ListSince limit 异常: %d %v", len(limited), err)
	}

	if rows, total, err := repo.ListBy(&notifydata.QueryRequest{Level: notifydata.LevelInfo, Page: 1, Size: 10}); err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("按级别筛选异常: %d/%d %v", len(rows), total, err)
	}
	if _, total, err := repo.ListBy(&notifydata.QueryRequest{Read: notifydata.ReadFilterUnread, Page: 1, Size: 10}); err != nil || total != 2 {
		t.Fatalf("未读筛选异常: %d %v", total, err)
	}
	if _, total, err := repo.ListBy(&notifydata.QueryRequest{Read: notifydata.ReadFilterRead, Page: 1, Size: 10}); err != nil || total != 1 {
		t.Fatalf("已读筛选异常: %d %v", total, err)
	}
	if rows, total, err := repo.ListBy(nil); err != nil || total != 3 || len(rows) != 3 {
		t.Fatalf("nil 查询应返回全部: %d/%d %v", len(rows), total, err)
	}

	if n, err := repo.CountUnread(); err != nil || n != 2 {
		t.Fatalf("CountUnread 异常: %d %v", n, err)
	}
	if n, err := repo.CountAll(); err != nil || n != 3 {
		t.Fatalf("CountAll 异常: %d %v", n, err)
	}

	if n, err := repo.MarkRead(rows[0].ID); err != nil || n != 1 {
		t.Fatalf("MarkRead 单条异常: %d %v", n, err)
	}
	if n, err := repo.MarkRead(rows[0].ID); err != nil || n != 0 {
		t.Fatalf("重复标记不应计数: %d %v", n, err)
	}
	if n, err := repo.MarkRead(0); err != nil || n != 1 {
		t.Fatalf("MarkRead 全部异常: %d %v", n, err)
	}
	if n, _ := repo.CountUnread(); n != 0 {
		t.Fatalf("标记后未读应为 0，实际 %d", n)
	}

	if n, err := repo.Delete(rows[0].ID); err != nil || n != 1 {
		t.Fatalf("Delete 异常: %d %v", n, err)
	}
	if _, err := repo.Delete(rows[0].ID); err != berrors.ErrNotFound {
		t.Fatalf("删除不存在的消息应返回 ErrNotFound, got %v", err)
	}
}
