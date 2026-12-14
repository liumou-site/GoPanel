package aiassistant

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"
	dnsaccountdata "cnb.cool/liumou178/GoPanel/internal/model/dnsaccount"
	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"
	certificaterepo "cnb.cool/liumou178/GoPanel/internal/repository/certificate"
	dnsaccountrepo "cnb.cool/liumou178/GoPanel/internal/repository/dnsaccount"
	proxyrepo "cnb.cool/liumou178/GoPanel/internal/repository/proxy"
	upstreamrepo "cnb.cool/liumou178/GoPanel/internal/repository/upstream"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// setupPanelEnv 准备一个隔离的 SQLite 库，并清空面板概览缓存。
func setupPanelEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "ai-panel.db")})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	store.SetDefault(db)
	if err = store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	panelCache.mu.Lock()
	panelCache.view, panelCache.expire = nil, time.Time{}
	panelCache.mu.Unlock()
	t.Cleanup(func() {
		panelCache.mu.Lock()
		panelCache.view, panelCache.expire = nil, time.Time{}
		panelCache.mu.Unlock()
		store.SetDefault(nil)
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
}

// TestPanelContextSnapshot 概览必须把「谁快过期 / 哪台离线 / 哪个站点指向谁」写清楚，
// 否则助手只能拿到一堆数量，被迫反问或猜测。
func TestPanelContextSnapshot(t *testing.T) {
	setupPanelEnv(t)

	cert := &certificatedata.Certificate{
		Name: "example-cert", Domains: "example.com",
		NotAfter: uint(time.Now().AddDate(0, 0, 3).Unix()),
	}
	if err := certificaterepo.New().Create(cert); err != nil {
		t.Fatalf("创建证书失败: %v", err)
	}
	group := &upstreamdata.Upstream{Name: "web-group"}
	if err := upstreamrepo.NewUpstream().Create(group); err != nil {
		t.Fatalf("创建上游失败: %v", err)
	}
	node := &upstreamdata.Node{Name: "web-1", Protocol: upstreamdata.NodeProtocolHTTP, Address: `10.0.0.11`, Port: 8080, Online: `off`, Status: `enabled`}
	if err := upstreamrepo.NewNode().Create(node); err != nil {
		t.Fatalf("创建后端节点失败: %v", err)
	}
	site := &proxydata.ReverseProxy{
		Name: "站点A", Type: proxydata.SiteTypeReverse, Domain: "example.com", ListenPort: 443,
		UpstreamUuid: group.Uuid, SslEnabled: `on`, SslCertUuid: cert.Uuid, Status: `enabled`,
	}
	if err := proxyrepo.New().Create(site); err != nil {
		t.Fatalf("创建站点失败: %v", err)
	}
	account := &dnsaccountdata.Account{
		Name: "ali-prod", Provider: `alidns`,
		ConnStatus: dnsaccountdata.ConnStatusFail, ConnMessage: `InvalidAccessKeyId`,
	}
	if err := dnsaccountrepo.New().Create(account); err != nil {
		t.Fatalf("创建 DNS 账号失败: %v", err)
	}

	view, err := (&Service{}).PanelContext()
	if err != nil {
		t.Fatalf("读取面板概览失败: %v", err)
	}
	if !strings.Contains(view.Summary, `采集时间`) {
		t.Fatalf("概览摘要缺少采集时间: %s", view.Summary)
	}
	text := strings.Join(view.Lines, "\n")
	required := []string{
		`反向代理站点：1 个`,
		`需关注 · 证书到期`,
		`example-cert`,
		`天后到期`,
		`需关注 · 后端节点离线`,
		`web-1（10.0.0.11:8080`,
		`需关注 · DNS 账号连接失败`,
		`InvalidAccessKeyId`,
		`站点清单（共 1 个`,
		`example.com`,
		`上游「web-group」`,
		`SSL 证书「example-cert」`,
	}
	for _, want := range required {
		if !strings.Contains(text, want) {
			t.Fatalf("概览缺少 %q，实际：\n%s", want, text)
		}
	}
}
