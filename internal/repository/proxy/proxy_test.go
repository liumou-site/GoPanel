package proxy

import (
	"path/filepath"
	"strings"
	"testing"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"

	"cnb.cool/liumou178/GoPanel/internal/config"
	upstreamrepo "cnb.cool/liumou178/GoPanel/internal/repository/upstream"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "proxy.db")})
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

func TestProxyCRUD(t *testing.T) {
	newTestEnv(t)
	repo := New()
	p := &proxydata.ReverseProxy{Name: "web", Domain: "example.com"}
	if err := repo.Create(p); err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	got, err := repo.GetBy(&proxydata.QueryRequest{Uuid: p.Uuid})
	if err != nil || strings.Compare(got.Name, "web") != 0 {
		t.Fatalf("查询异常: %v", err)
	}
	rows, total, err := repo.List(&proxydata.QueryRequest{LikeName: "web", Page: 1, Size: 10})
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("列表异常: rows=%d total=%d err=%v", len(rows), total, err)
	}
	if err := repo.Delete(&proxydata.QueryRequest{Uuid: p.Uuid}); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
}

func TestProxyListByDeployTarget(t *testing.T) {
	newTestEnv(t)
	repo := New()
	for _, p := range []*proxydata.ReverseProxy{
		{Name: "caddy-site", Domain: "a.example.com", DeployTarget: "caddy@native", ConfFile: "/etc/caddy/sites/a.conf"},
		{Name: "nginx-site", Domain: "b.example.com", DeployTarget: "nginx@native", ConfFile: "/etc/nginx/sites/b.conf"},
		{Name: "undeployed", Domain: "c.example.com"},
	} {
		if err := repo.Create(p); err != nil {
			t.Fatalf("创建失败: %v", err)
		}
	}
	target := "caddy@native"
	rows, total, err := repo.List(&proxydata.QueryRequest{DeployTarget: &target, Page: 1, Size: 10})
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("按落盘目标过滤异常: rows=%d total=%d err=%v", len(rows), total, err)
	}
	if strings.Compare(rows[0].Name, "caddy-site") != 0 {
		t.Fatalf("过滤结果异常: %s", rows[0].Name)
	}
	// 空过滤条件不过滤（未落盘站点同样返回）
	rows, total, err = repo.List(&proxydata.QueryRequest{Page: 1, Size: 10})
	if err != nil || total != 3 {
		t.Fatalf("无条件列表异常: rows=%d total=%d err=%v", len(rows), total, err)
	}
}

func TestProxyListByCert(t *testing.T) {
	newTestEnv(t)
	repo := New()
	cert7 := "0192d3e4-0000-7000-8000-000000000007"
	cert8 := "0192d3e4-0000-7000-8000-000000000008"
	for _, p := range []*proxydata.ReverseProxy{
		{Name: "site-a", Domain: "a.example.com", SslCertUuid: cert7, SslEnabled: "on"},
		{Name: "site-b", Domain: "b.example.com", SslCertUuid: cert7, SslEnabled: "on"},
		{Name: "site-c", Domain: "c.example.com", SslCertUuid: cert8, SslEnabled: "on"},
		{Name: "site-d", Domain: "d.example.com"},
	} {
		if err := repo.Create(p); err != nil {
			t.Fatalf("创建失败: %v", err)
		}
	}
	rows, err := repo.ListByCert(cert7)
	if err != nil {
		t.Fatalf("按证书查询失败: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("应返回 2 个绑定站点，实际 %d", len(rows))
	}
	if strings.Compare(rows[0].Name, "site-a") != 0 || strings.Compare(rows[1].Name, "site-b") != 0 {
		t.Fatalf("返回站点不符: %s, %s", rows[0].Name, rows[1].Name)
	}
	if rows, err := repo.ListByCert("0192d3e4-0000-7000-8000-000000000099"); err != nil || len(rows) != 0 {
		t.Fatalf("未引用证书应返回空: %v %v", rows, err)
	}
}

func TestProxyUpstreamRef(t *testing.T) {
	newTestEnv(t)
	repo := New()

	// 站点经 upstream_uuid 直挂上游组：一站点至多一个上游，可多站点复用同组
	up1 := "0192d3e4-0000-7000-8000-000000000001"
	up2 := "0192d3e4-0000-7000-8000-000000000002"
	for _, p := range []*proxydata.ReverseProxy{
		{Name: "web-a", Domain: "a.example.com", UpstreamUuid: up1},
		{Name: "web-b", Domain: "b.example.com", UpstreamUuid: up1},
		{Name: "web-c", Domain: "c.example.com", UpstreamUuid: up2},
		{Name: "web-d", Domain: "d.example.com"},
	} {
		if err := repo.Create(p); err != nil {
			t.Fatalf("创建失败: %v", err)
		}
	}
	rows, err := repo.ListByUpstreamUuids([]string{up1, up2})
	if err != nil {
		t.Fatalf("按上游查询失败: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("应返回 3 个绑定站点，实际 %d", len(rows))
	}
	if strings.Compare(rows[0].Name, "web-a") != 0 || strings.Compare(rows[1].Name, "web-b") != 0 || strings.Compare(rows[2].Name, "web-c") != 0 {
		t.Fatalf("返回站点不符: %s, %s, %s", rows[0].Name, rows[1].Name, rows[2].Name)
	}
	if empty, err := repo.ListByUpstreamUuids(nil); err != nil || len(empty) != 0 {
		t.Fatalf("空上游集合应返回空: %v %v", empty, err)
	}
}

func TestTxCreateWithUpstream(t *testing.T) {
	newTestEnv(t)
	repo := New()

	// 导入链路：站点 + 上游组 + 节点绑定同一事务落库，站点直挂上游
	m := &proxydata.ReverseProxy{Name: "imported", Domain: "import.example.com", ListenPort: 8080}
	upstream := &upstreamdata.Upstream{Name: "imported"}
	upstream.ApplyDefaults()
	nodes := []upstreamdata.Node{{Name: "10.0.0.1:80", Protocol: upstreamdata.NodeProtocolHTTP, Address: "10.0.0.1", Port: 80}}
	if err := repo.TxCreateWithUpstream(m, upstream, nodes); err != nil {
		t.Fatalf("事务建档失败: %v", err)
	}
	if strings.Compare(m.UpstreamUuid, "") == 0 || strings.Compare(m.UpstreamUuid, upstream.Uuid) != 0 {
		t.Fatalf("站点应直挂上游组: %q", m.UpstreamUuid)
	}
	bindMap, err := upstreamrepo.NewNodeBind().ListByUpstreamUuids([]string{upstream.Uuid})
	if err != nil || len(bindMap[upstream.Uuid]) != 1 {
		t.Fatalf("上游节点绑定异常: %v %v", bindMap, err)
	}

	// 无上游的静态站点：不建上游组，upstream_uuid 留空
	staticSite := &proxydata.ReverseProxy{Name: "plain", Type: "static", SiteDir: "/www/wwwroot/plain"}
	if err := repo.TxCreateWithUpstream(staticSite, nil, nil); err != nil {
		t.Fatalf("静态站点事务建档失败: %v", err)
	}
	got, err := repo.GetBy(&proxydata.QueryRequest{Uuid: staticSite.Uuid})
	if err != nil || strings.Compare(got.UpstreamUuid, "") != 0 {
		t.Fatalf("静态站点不应绑定上游: %v %q", err, got.UpstreamUuid)
	}
}
