package proxy

import (
	"path/filepath"
	"testing"

	proxydata "cnb.cool/liumou.site/GoPanel/internal/model/proxy"

	"cnb.cool/liumou.site/GoPanel/internal/config"
	"cnb.cool/liumou.site/GoPanel/internal/store"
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
	if err != nil || got.Name != "web" {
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
	if rows[0].Name != "caddy-site" {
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
	if rows[0].Name != "site-a" || rows[1].Name != "site-b" {
		t.Fatalf("返回站点不符: %s, %s", rows[0].Name, rows[1].Name)
	}
	if rows, err := repo.ListByCert("0192d3e4-0000-7000-8000-000000000099"); err != nil || len(rows) != 0 {
		t.Fatalf("未引用证书应返回空: %v %v", rows, err)
	}
}

func TestProxyBind(t *testing.T) {
	newTestEnv(t)
	repo := New()
	bind := NewBind()

	p := &proxydata.ReverseProxy{Name: "web", Domain: "example.com"}
	_ = repo.Create(p)
	up1 := "0192d3e4-0000-7000-8000-000000000001"
	up2 := "0192d3e4-0000-7000-8000-000000000002"
	for _, upUuid := range []string{up1, up2} {
		if err := bind.Create(&proxydata.UpstreamBind{ProxyUuid: p.Uuid, UpstreamUuid: upUuid}); err != nil {
			t.Fatalf("创建绑定失败: %v", err)
		}
	}
	if n, err := bind.CountByProxy(p.Uuid); err != nil || n != 2 {
		t.Fatalf("绑定数异常: n=%d err=%v", n, err)
	}
	grouped, err := bind.ListByProxyUuids([]string{p.Uuid})
	if err != nil || len(grouped[p.Uuid]) != 2 {
		t.Fatalf("批量查询异常: len=%d err=%v", len(grouped[p.Uuid]), err)
	}
	counts, err := bind.CountByProxyUuids([]string{p.Uuid})
	if err != nil || counts[p.Uuid] != 2 {
		t.Fatalf("批量统计异常: %v", err)
	}
	if n, err := bind.DeleteByUpstream(up1); err != nil || n != 1 {
		t.Fatalf("删除绑定异常: n=%d err=%v", n, err)
	}
}
