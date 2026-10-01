package upstream

import (
	"errors"
	"path/filepath"
	"testing"

	upstreamdata "cnb.cool/liumou.site/GoPanel/internal/model/upstream"

	"cnb.cool/liumou.site/GoPanel/internal/config"
	berrors "cnb.cool/liumou.site/GoPanel/internal/errors"
	"cnb.cool/liumou.site/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "upstream.db")})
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

func TestUpstreamCRUD(t *testing.T) {
	newTestEnv(t)
	repo := NewUpstream()

	u := &upstreamdata.Upstream{Name: "demo", Protocol: "http"}
	u.ApplyDefaults()
	if err := repo.Create(u); err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	if u.Id == 0 {
		t.Fatal("主键未回填")
	}
	got, err := repo.GetBy(&upstreamdata.QueryRequest{ID: &u.Id})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if got.Name != "demo" {
		t.Fatalf("名称不匹配: %s", got.Name)
	}

	got.Name = "renamed"
	if err := repo.Update(got); err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	rows, total, err := repo.List(&upstreamdata.QueryRequest{LikeName: "renamed", Page: 1, Size: 10})
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("列表查询异常: rows=%d total=%d err=%v", len(rows), total, err)
	}

	if _, err := repo.GetBy(&upstreamdata.QueryRequest{ID: uintPtr(99999)}); !errors.Is(err, berrors.ErrNotFound) {
		t.Fatalf("未找到应返回 ErrNotFound: %v", err)
	}
	if err := repo.Delete(&upstreamdata.QueryRequest{ID: &u.Id}); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	n, err := repo.Count(&upstreamdata.QueryRequest{})
	if err != nil || n != 0 {
		t.Fatalf("删除后应无记录: n=%d err=%v", n, err)
	}
}

func TestUpstreamNode(t *testing.T) {
	newTestEnv(t)
	up := NewUpstream()
	nodes := NewNode()

	u := &upstreamdata.Upstream{Name: "srv", Protocol: "http"}
	u.ApplyDefaults()
	if err := up.Create(u); err != nil {
		t.Fatalf("创建上游失败: %v", err)
	}
	n := &upstreamdata.Node{UpstreamId: u.Id, Address: "127.0.0.1", Port: 8080}
	n.ApplyDefaults()
	if err := nodes.Create(n); err != nil {
		t.Fatalf("创建节点失败: %v", err)
	}
	n2 := &upstreamdata.Node{UpstreamId: u.Id, Address: "127.0.0.1", Port: 8081}
	n2.ApplyDefaults()
	if err := nodes.Create(n2); err != nil {
		t.Fatalf("创建节点2失败: %v", err)
	}

	byUpstream, total, err := nodes.List(&upstreamdata.NodeQueryRequest{UpstreamID: &u.Id, Page: 1, Size: 10})
	if err != nil || total != 2 || len(byUpstream) != 2 {
		t.Fatalf("按上游查询异常: len=%d total=%d err=%v", len(byUpstream), total, err)
	}
	grouped, err := nodes.ListByUpstreamIds([]uint{u.Id})
	if err != nil || len(grouped[u.Id]) != 2 {
		t.Fatalf("批量查询异常: len=%d err=%v", len(grouped[u.Id]), err)
	}
	if err := nodes.UpdateStatus(n.Id, "Y", 1); err != nil {
		t.Fatalf("更新状态失败: %v", err)
	}
	got, err := nodes.GetBy(&upstreamdata.NodeQueryRequest{ID: &n.Id})
	if err != nil || got.Online != "Y" {
		t.Fatalf("状态未更新: online=%s err=%v", got.Online, err)
	}
}

func TestUpstreamQueryFilters(t *testing.T) {
	newTestEnv(t)
	up := NewUpstream()
	nodes := NewNode()

	u1 := &upstreamdata.Upstream{Name: "api-a", Protocol: "http", Status: "enabled", Online: "on"}
	u1.ApplyDefaults()
	if err := up.Create(u1); err != nil {
		t.Fatalf("创建上游失败: %v", err)
	}
	n1 := &upstreamdata.Node{UpstreamId: u1.Id, Name: "node-1", Address: "10.0.0.1", Port: 80, Online: "on"}
	n1.ApplyDefaults()
	if err := nodes.Create(n1); err != nil {
		t.Fatalf("创建节点失败: %v", err)
	}

	u2 := &upstreamdata.Upstream{Name: "api-b", Protocol: "tcp", Status: "disabled", Online: "off"}
	u2.ApplyDefaults()
	if err := up.Create(u2); err != nil {
		t.Fatalf("创建上游失败: %v", err)
	}

	// 按在线状态筛选
	online := "on"
	rows, total, err := up.List(&upstreamdata.QueryRequest{Online: &online, Size: -1})
	if err != nil || total != 1 || len(rows) != 1 || rows[0].Id != u1.Id {
		t.Fatalf("按在线状态筛选异常: total=%d len=%d err=%v", total, len(rows), err)
	}

	// 按协议筛选
	protocol := "tcp"
	rows, total, err = up.List(&upstreamdata.QueryRequest{Protocol: &protocol, Size: -1})
	if err != nil || total != 1 || rows[0].Id != u2.Id {
		t.Fatalf("按协议筛选异常: total=%d len=%d err=%v", total, len(rows), err)
	}

	// 按后端节点地址模糊匹配
	rows, total, err = up.List(&upstreamdata.QueryRequest{LikeNode: "10.0.0", Size: -1})
	if err != nil || total != 1 || rows[0].Id != u1.Id {
		t.Fatalf("按节点地址筛选异常: total=%d len=%d err=%v", total, len(rows), err)
	}

	// 按后端节点名称模糊匹配
	rows, total, err = up.List(&upstreamdata.QueryRequest{LikeNode: "node-1", Size: -1})
	if err != nil || total != 1 || rows[0].Id != u1.Id {
		t.Fatalf("按节点名称筛选异常: total=%d len=%d err=%v", total, len(rows), err)
	}

	// 节点列表按在线状态筛选
	on := "on"
	ns, ntotal, err := nodes.List(&upstreamdata.NodeQueryRequest{UpstreamID: &u1.Id, Online: &on, Page: 1, Size: 10})
	if err != nil || ntotal != 1 || len(ns) != 1 {
		t.Fatalf("节点按在线状态筛选异常: total=%d len=%d err=%v", ntotal, len(ns), err)
	}

	// 节点列表按地址模糊匹配
	ns, ntotal, err = nodes.List(&upstreamdata.NodeQueryRequest{UpstreamID: &u1.Id, LikeAddress: "10.0.0", Page: 1, Size: 10})
	if err != nil || ntotal != 1 || len(ns) != 1 {
		t.Fatalf("节点按地址筛选异常: total=%d len=%d err=%v", ntotal, len(ns), err)
	}
}

func uintPtr(v uint) *uint { return &v }
