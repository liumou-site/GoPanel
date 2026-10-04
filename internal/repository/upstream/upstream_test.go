package upstream

import (
	"errors"
	"path/filepath"
	"testing"

	upstreamdata "cnb.cool/liumou.site/GoPanel/internal/model/upstream"

	"cnb.cool/liumou.site/GoPanel/internal/config"
	berrors "cnb.cool/liumou.site/GoPanel/internal/errors"
	"cnb.cool/liumou.site/GoPanel/internal/store"

	"gorm.io/gorm"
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
	binds := NewNodeBind()

	n := &upstreamdata.Node{Name: "node-8080", Address: "127.0.0.1", Port: 8080}
	n.ApplyDefaults()
	if err := nodes.Create(n); err != nil {
		t.Fatalf("创建节点失败: %v", err)
	}
	n2 := &upstreamdata.Node{Name: "node-8081", Address: "127.0.0.1", Port: 8081}
	n2.ApplyDefaults()
	if err := nodes.Create(n2); err != nil {
		t.Fatalf("创建节点2失败: %v", err)
	}

	// 上游事务创建 + 绑定写入（同一事务语义与 service 层一致）
	u := &upstreamdata.Upstream{Name: "srv", Protocol: "http"}
	u.ApplyDefaults()
	bindList := []upstreamdata.NodeBind{{NodeId: n.Id, Weight: 1}, {NodeId: n2.Id, Weight: 2}}
	if err := up.TxCreate(u, bindList); err != nil {
		t.Fatalf("事务创建上游+绑定失败: %v", err)
	}
	if u.Id == 0 {
		t.Fatal("主键未回填")
	}
	grouped, err := binds.ListByUpstreamIds([]uint{u.Id})
	if err != nil || len(grouped[u.Id]) != 2 {
		t.Fatalf("批量查询绑定异常: len=%d err=%v", len(grouped[u.Id]), err)
	}
	if grouped[u.Id][0].NodeId != n.Id || grouped[u.Id][0].Weight != 1 {
		t.Fatalf("绑定内容不匹配: %+v", grouped[u.Id][0])
	}

	if err := nodes.UpdateStatus(n.Id, "Y", 1); err != nil {
		t.Fatalf("更新状态失败: %v", err)
	}
	got, err := nodes.GetBy(&upstreamdata.NodeQueryRequest{ID: &n.Id})
	if err != nil || got.Online != "Y" {
		t.Fatalf("状态未更新: online=%s err=%v", got.Online, err)
	}

	// 按地址+端口复用查询（导入/自动创建链路用）
	dup, err := nodes.GetByAddressPort("127.0.0.1", 8080)
	if err != nil || dup.Id != n.Id {
		t.Fatalf("按地址端口查询异常: id=%d err=%v", dup.Id, err)
	}

	// 删除上游只解除绑定，节点资源保留
	if _, err := up.TxDelete(u.Id); err != nil {
		t.Fatalf("删除上游失败: %v", err)
	}
	remain, err := binds.CountByNodeIds([]uint{n.Id})
	if err != nil || remain[n.Id] != 0 {
		t.Fatalf("删除上游后绑定应清空: %+v err=%v", remain, err)
	}
	if _, err := nodes.GetBy(&upstreamdata.NodeQueryRequest{ID: &n.Id}); err != nil {
		t.Fatalf("节点资源不应随上游删除: %v", err)
	}
}

func TestUpstreamQueryFilters(t *testing.T) {
	newTestEnv(t)
	up := NewUpstream()
	nodes := NewNode()
	binds := NewNodeBind()

	u1 := &upstreamdata.Upstream{Name: "api-a", Protocol: "http", Status: "enabled", Online: "on"}
	u1.ApplyDefaults()
	if err := up.Create(u1); err != nil {
		t.Fatalf("创建上游失败: %v", err)
	}
	n1 := &upstreamdata.Node{Name: "node-1", Address: "10.0.0.1", Port: 80, Online: "on"}
	n1.ApplyDefaults()
	if err := nodes.Create(n1); err != nil {
		t.Fatalf("创建节点失败: %v", err)
	}
	if err := store.WithTx(func(tx *gorm.DB) error {
		return binds.TxReplace(tx, u1.Id, []upstreamdata.NodeBind{{NodeId: n1.Id}})
	}); err != nil {
		t.Fatalf("写入绑定失败: %v", err)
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

	// 按后端节点地址模糊匹配（经绑定关系反查）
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
	ns, ntotal, err := nodes.List(&upstreamdata.NodeQueryRequest{Online: &on, Page: 1, Size: 10})
	if err != nil || ntotal != 1 || len(ns) != 1 {
		t.Fatalf("节点按在线状态筛选异常: total=%d len=%d err=%v", ntotal, len(ns), err)
	}

	// 节点列表按地址模糊匹配
	ns, ntotal, err = nodes.List(&upstreamdata.NodeQueryRequest{LikeAddress: "10.0.0", Page: 1, Size: 10})
	if err != nil || ntotal != 1 || len(ns) != 1 {
		t.Fatalf("节点按地址筛选异常: total=%d len=%d err=%v", ntotal, len(ns), err)
	}
}

func uintPtr(v uint) *uint { return &v }
