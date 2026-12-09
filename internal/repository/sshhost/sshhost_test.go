package sshhost

import (
	"path/filepath"
	"strings"
	"testing"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "sshhost.db")})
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

func TestSshHost(t *testing.T) {
	newTestEnv(t)
	repo := New()
	prodUuid := "0192d3e4-0000-7000-8000-000000000001"
	devUuid := "0192d3e4-0000-7000-8000-000000000002"
	var hosts []*bastiondata.Host
	for i, name := range []string{"prod-web", "prod-db", "dev-web"} {
		h := &bastiondata.Host{Name: name, GroupUuid: prodUuid, Host: "10.0.0.1", Port: 22, Username: "root"}
		if i == 2 {
			h.GroupUuid = devUuid
		}
		if err := repo.Create(h); err != nil {
			t.Fatalf("创建失败: %v", err)
		}
		hosts = append(hosts, h)
	}
	if err := repo.UpdateStatus(hosts[0].Uuid, "ok", ""); err != nil {
		t.Fatalf("更新状态失败: %v", err)
	}
	got, err := repo.GetBy(&bastiondata.QueryRequest{Uuid: hosts[0].Uuid})
	if err != nil || strings.Compare(got.Status, "ok") != 0 {
		t.Fatalf("状态未更新: %+v err=%v", got, err)
	}
	rows, total, err := repo.List(&bastiondata.QueryRequest{GroupUuid: prodUuid, Page: 1, Size: 10})
	if err != nil || total != 2 || len(rows) != 2 {
		t.Fatalf("按分组查询异常: rows=%d total=%d err=%v", len(rows), total, err)
	}
	groups, err := repo.Groups()
	if err != nil || len(groups) != 2 {
		t.Fatalf("分组列表异常: %v err=%v", groups, err)
	}
	rows, total, err = repo.List(&bastiondata.QueryRequest{Keyword: "db", Page: 1, Size: 10})
	if err != nil || total != 1 || strings.Compare(rows[0].Name, "prod-db") != 0 {
		t.Fatalf("关键词查询异常: rows=%d total=%d err=%v", len(rows), total, err)
	}
}
