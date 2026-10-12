package loginlog

import (
	"path/filepath"
	"testing"
	"time"

	ngingdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/nging"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/config"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/model/loginlog"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/store"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/util"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "loginlog.db")})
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

func TestLoginLogCRUD(t *testing.T) {
	newTestEnv(t)
	repo := New()

	now := util.ToUint(time.Now().Unix())
	rows := []*ngingdata.LoginLog{
		{OwnerType: "user", Username: "admin", Success: "Y", IpAddress: "10.0.0.1", Created: now - 3600},
		{OwnerType: "user", Username: "admin", Success: "N", Failmsg: "密码错误", IpAddress: "10.0.0.2", Created: now},
	}
	for _, m := range rows {
		if err := repo.Add(m); err != nil {
			t.Fatalf("写入失败: %v", err)
		}
	}

	// 全量列表
	all, page, err := repo.List(&loginlog.ListParams{OwnerType: "", Username: "", Success: "", Page: 1, Size: 10})
	if err != nil || len(all) != 2 || page.Total != 2 {
		t.Fatalf("全量列表异常: rows=%d total=%d err=%v", len(all), page.Total, err)
	}

	// 按用户过滤
	filtered, _, err := repo.List(&loginlog.ListParams{OwnerType: "user", Username: "admin", Success: "", Page: 1, Size: 10})
	if err != nil || len(filtered) != 2 {
		t.Fatalf("按用户过滤异常: %d %v", len(filtered), err)
	}

	// 按成功/失败过滤
	ok, _, err := repo.List(&loginlog.ListParams{OwnerType: "", Username: "", Success: "Y", Page: 1, Size: 10})
	if err != nil || len(ok) != 1 {
		t.Fatalf("按成功过滤异常: %d %v", len(ok), err)
	}
	fail, _, err := repo.List(&loginlog.ListParams{OwnerType: "", Username: "", Success: "N", Page: 1, Size: 10})
	if err != nil || len(fail) != 1 || fail[0].Failmsg != "密码错误" {
		t.Fatalf("按失败过滤异常: %d %v", len(fail), err)
	}

	// 删除指定时间之前的记录（另一条更早记录）
	older := &ngingdata.LoginLog{OwnerType: "user", Username: "old", Success: "Y", Created: now - 72*3600}
	if err := repo.Add(older); err != nil {
		t.Fatalf("写入失败: %v", err)
	}
	if err := repo.DeleteBefore(time.Unix(int64(now-48*3600), 0)); err != nil {
		t.Fatalf("清理失败: %v", err)
	}
	remain, _, err := repo.List(&loginlog.ListParams{OwnerType: "", Username: "", Success: "", Page: 1, Size: 10})
	if err != nil || len(remain) != 2 {
		t.Fatalf("清理后应剩 2 条，实际 %d %v", len(remain), err)
	}
}
