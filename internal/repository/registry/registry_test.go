package registry

import (
	"path/filepath"
	"testing"

	registrydata "cnb.cool/liumou178/GoPanel/internal/model/registry"

	"cnb.cool/liumou178/GoPanel/internal/config"
	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "registry.db")})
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

func TestRegistryRepo(t *testing.T) {
	newTestEnv(t)
	repo := New()

	dockerhub := &registrydata.Registry{Name: "docker.io", URL: "docker.io", Protocol: registrydata.ProtocolHTTPS, Auth: true, Username: "u", Password: "p"}
	mirror := &registrydata.Registry{Name: "mirror", URL: "mirror.local:5000", Protocol: registrydata.ProtocolHTTP}
	for _, m := range []*registrydata.Registry{dockerhub, mirror} {
		if err := repo.Create(m); err != nil {
			t.Fatalf("创建失败: %v", err)
		}
		if m.Id == 0 || m.Created == 0 || m.Updated == 0 {
			t.Fatalf("Create 未重置主键/未回填时间戳: %+v", m)
		}
	}

	got, err := repo.GetBy(&registrydata.QueryRequest{Name: "docker.io"})
	if err != nil || got.URL != "docker.io" {
		t.Fatalf("GetBy(name) 异常: %v %+v", err, got)
	}
	if got, err = repo.GetBy(&registrydata.QueryRequest{Id: mirror.Id}); err != nil || got.Name != "mirror" {
		t.Fatalf("GetBy(id) 异常: %v %+v", err, got)
	}
	if _, err := repo.GetBy(&registrydata.QueryRequest{Name: "none"}); err != berrors.ErrNotFound {
		t.Fatalf("不存在的仓库应返回 ErrNotFound, got %v", err)
	}

	if rows, err := repo.List(nil); err != nil || len(rows) != 2 {
		t.Fatalf("List(nil) 异常: %d %v", len(rows), err)
	}
	if rows, err := repo.List(&registrydata.QueryRequest{Keyword: "mirror.local"}); err != nil || len(rows) != 1 {
		t.Fatalf("按地址关键字筛选异常: %d %v", len(rows), err)
	}

	if err := repo.UpdateStatus(mirror.Id, registrydata.StatusFail, "connection refused"); err != nil {
		t.Fatalf("UpdateStatus 失败: %v", err)
	}
	got, _ = repo.GetBy(&registrydata.QueryRequest{Id: mirror.Id})
	if got.Status != registrydata.StatusFail || got.Message != "connection refused" {
		t.Fatalf("UpdateStatus 未生效: %+v", got)
	}

	dockerhub.Auth = false
	if err := repo.Update(dockerhub); err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	got, _ = repo.GetBy(&registrydata.QueryRequest{Name: "docker.io"})
	if got.Auth {
		t.Fatalf("更新未生效: %+v", got)
	}

	if err := repo.Delete(mirror.Id); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if rows, _ := repo.List(nil); len(rows) != 1 {
		t.Fatalf("删除后应剩 1 条，实际 %d", len(rows))
	}
}
