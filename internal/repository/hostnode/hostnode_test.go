package hostnode

import (
	"path/filepath"
	"strings"
	"testing"

	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "hostnode.db")})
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

func TestHostNode(t *testing.T) {
	newTestEnv(t)
	repo := New()
	n := &hostnodedata.HostNode{Name: "node-1", Address: "10.0.0.1"}
	if err := repo.Create(n); err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	if err := repo.UpdateStatus(&hostnodedata.StatusUpdate{Uuid: n.Uuid, Status: "online", Version: "1.0", OS: "linux", Arch: "amd64", LastCheckAt: 1}); err != nil {
		t.Fatalf("更新状态失败: %v", err)
	}
	got, err := repo.GetBy(&hostnodedata.QueryRequest{Uuid: &n.Uuid})
	if err != nil || strings.Compare(got.Status, "online") != 0 || strings.Compare(got.Version, "1.0") != 0 {
		t.Fatalf("状态未更新: %+v err=%v", got, err)
	}
	rows, total, err := repo.List(&hostnodedata.QueryRequest{LikeName: "node", Page: 1, Size: 10})
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("列表异常: rows=%d total=%d err=%v", len(rows), total, err)
	}
}
