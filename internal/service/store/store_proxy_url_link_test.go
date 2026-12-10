package service

// store_proxy_url_link_test.go 已安装应用与上游/节点的关联测试：
// 上游自身来源应用与「手工上游引用应用节点」两条路径都要能产出域名地址。

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/model/enum"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

var (
	proxyLinkDBOnce sync.Once
	proxyLinkDBErr  error
)

// ensureProxyLinkDB 准备进程内共享的临时库（首次建库并迁移全部表）。
func ensureProxyLinkDB(t *testing.T) {
	t.Helper()
	proxyLinkDBOnce.Do(func() {
		dir, err := os.MkdirTemp(``, `gopanel-store-proxy-link-`)
		if err != nil {
			proxyLinkDBErr = err
			return
		}
		db, err := store.Open(config.DB{
			Type:     `sqlite`,
			Database: filepath.ToSlash(filepath.Join(dir, `store.db`)),
		})
		if err != nil {
			proxyLinkDBErr = err
			return
		}
		store.SetDefault(db)
		proxyLinkDBErr = store.Migrate(db)
	})
	if proxyLinkDBErr != nil {
		t.Fatalf("准备测试库失败: %v", proxyLinkDBErr)
	}
}

func createLinkUpstream(t *testing.T, uuid, name, appIdent string) {
	t.Helper()
	db, err := store.GetDB()
	if err != nil {
		t.Fatalf("取库失败: %v", err)
	}
	row := &upstreamdata.Upstream{Uuid: uuid, Name: name, AppIdent: appIdent, Status: `enabled`, Online: `off`}
	if err := db.Create(row).Error; err != nil {
		t.Fatalf("创建上游失败: %v", err)
	}
}

func createLinkNode(t *testing.T, uuid, name, appIdent string) {
	t.Helper()
	db, err := store.GetDB()
	if err != nil {
		t.Fatalf("取库失败: %v", err)
	}
	row := &upstreamdata.Node{
		Uuid: uuid, Name: name, Address: `127.0.0.1`, Port: 9000,
		AppIdent: appIdent, Status: `enabled`, Online: `off`,
	}
	if err := db.Create(row).Error; err != nil {
		t.Fatalf("创建节点失败: %v", err)
	}
}

func createLinkBind(t *testing.T, upstreamUUID, nodeUUID string) {
	t.Helper()
	db, err := store.GetDB()
	if err != nil {
		t.Fatalf("取库失败: %v", err)
	}
	row := &upstreamdata.NodeBind{UpstreamUuid: upstreamUUID, NodeUuid: nodeUUID, Weight: 1, Backup: `off`}
	if err := db.Create(row).Error; err != nil {
		t.Fatalf("创建绑定失败: %v", err)
	}
}

// linkSite 站点夹具参数（函数参数上限 4 个，字段集中声明）。
type linkSite struct {
	uuid         string
	domain       string
	upstreamUUID string
	port         int
	ssl          bool
}

func createLinkSite(t *testing.T, in linkSite) {
	t.Helper()
	db, err := store.GetDB()
	if err != nil {
		t.Fatalf("取库失败: %v", err)
	}
	sslEnabled := enum.Off
	if in.ssl {
		sslEnabled = enum.On
	}
	row := &proxydata.ReverseProxy{
		Uuid: in.uuid, Name: in.uuid, Type: proxydata.SiteTypeReverse, Domain: in.domain,
		ListenPort: in.port, Path: `/`, UpstreamUuid: in.upstreamUUID, Status: enum.Enabled,
		SslEnabled: sslEnabled, Protocol: proxydata.SiteProtocolHTTP,
		LoadBalance: proxydata.LoadBalanceRoundRobin, AuthEnabled: enum.Off,
	}
	if err := db.Create(row).Error; err != nil {
		t.Fatalf("创建站点失败: %v", err)
	}
}

// TestFillInstalledProxyURLsByNodeAppIdent 手工上游（app_ident 为空）引用了
// 商店应用自动创建的后端节点时，也应为该应用产出域名地址。
func TestFillInstalledProxyURLsByNodeAppIdent(t *testing.T) {
	ensureProxyLinkDB(t)
	createLinkNode(t, `node-manual-openresty`, `manual-node`, `openresty-manual`)
	createLinkUpstream(t, `up-manual`, `manual-upstream`, ``)
	createLinkBind(t, `up-manual`, `node-manual-openresty`)
	createLinkSite(t, linkSite{uuid: `site-manual`, domain: `manual.example.com`, upstreamUUID: `up-manual`, port: 443, ssl: true})

	views := []*storedata.InstalledView{{Ident: `openresty-manual`}}
	fillInstalledProxyURLs(views)
	if len(views[0].ProxyURLs) != 1 || strings.Compare(views[0].ProxyURLs[0], `https://manual.example.com`) != 0 {
		t.Fatalf("节点来源应产出域名地址: %v", views[0].ProxyURLs)
	}
}

// TestFillInstalledProxyURLsByUpstreamAppIdent 上游自身记录来源应用时仍按原
// 路径产出（含非默认端口补齐），与节点来源互不影响。
func TestFillInstalledProxyURLsByUpstreamAppIdent(t *testing.T) {
	ensureProxyLinkDB(t)
	createLinkUpstream(t, `up-redis`, `redis-upstream`, `redis-owned`)
	createLinkSite(t, linkSite{uuid: `site-redis`, domain: `redis.example.com`, upstreamUUID: `up-redis`, port: 8080})

	hit := &storedata.InstalledView{Ident: `redis-owned`}
	miss := &storedata.InstalledView{Ident: `other-app`}
	fillInstalledProxyURLs([]*storedata.InstalledView{hit, miss})
	if len(hit.ProxyURLs) != 1 || strings.Compare(hit.ProxyURLs[0], `http://redis.example.com:8080`) != 0 {
		t.Fatalf("上游来源应产出带端口的域名地址: %v", hit.ProxyURLs)
	}
	if len(miss.ProxyURLs) != 0 {
		t.Fatalf("无关应用不应拿到地址: %v", miss.ProxyURLs)
	}
}

// TestFillInstalledProxyURLsSkipsNonReverse 非反向代理站点（静态/TCP）不产出地址。
func TestFillInstalledProxyURLsSkipsNonReverse(t *testing.T) {
	ensureProxyLinkDB(t)
	createLinkUpstream(t, `up-static`, `static-upstream`, `static-app`)
	db, err := store.GetDB()
	if err != nil {
		t.Fatalf("取库失败: %v", err)
	}
	row := &proxydata.ReverseProxy{
		Uuid: `site-static`, Name: `site-static`, Type: proxydata.SiteTypeStatic,
		Domain: `static.example.com`, ListenPort: 80, Path: `/`, UpstreamUuid: `up-static`,
		Status: `enabled`, SslEnabled: `off`, AuthEnabled: `off`,
	}
	if err := db.Create(row).Error; err != nil {
		t.Fatalf("创建静态站点失败: %v", err)
	}
	view := &storedata.InstalledView{Ident: `static-app`}
	fillInstalledProxyURLs([]*storedata.InstalledView{view})
	if len(view.ProxyURLs) != 0 {
		t.Fatalf("静态站点不应产出代理地址: %v", view.ProxyURLs)
	}
}
