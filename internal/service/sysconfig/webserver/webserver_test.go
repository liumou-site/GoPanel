package webserver

// webserver_test.go 落盘目标键解析与 1Panel 布局探测的纯逻辑单测。

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	proxydata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/proxy"
	servicemgrdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/servicemgr"
)

func TestParseKey(t *testing.T) {
	cases := []struct {
		key       string
		kind      string
		runMode   string
		container string
	}{
		{`nginx@native`, `nginx`, `native`, ``},
		{`openresty@docker:openresty`, `openresty`, `docker`, `openresty`},
		{`caddy@docker:my-caddy`, `caddy`, `docker`, `my-caddy`},
		{`nginx`, `nginx`, ``, ``},
	}
	for _, c := range cases {
		kind, runMode, container := ParseKey(c.key)
		if kind != c.kind || runMode != c.runMode || container != c.container {
			t.Errorf("ParseKey(%q) = (%q,%q,%q)，期望 (%q,%q,%q)",
				c.key, kind, runMode, container, c.kind, c.runMode, c.container)
		}
	}
}

func TestTargetKeyRoundTrip(t *testing.T) {
	native := &Target{Kind: KindNginx, RunMode: `native`}
	if native.TargetKey() != `nginx@native` {
		t.Fatalf("native TargetKey = %q", native.TargetKey())
	}
	docker := &Target{Kind: KindOpenResty, RunMode: `docker`, Container: `openresty`}
	if docker.TargetKey() != `openresty@docker:openresty` {
		t.Fatalf("docker TargetKey = %q", docker.TargetKey())
	}
}

func TestDetectPanelSitesDir(t *testing.T) {
	base := t.TempDir()
	confDir := filepath.Join(base, `conf.d`)
	if err := os.MkdirAll(confDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// 无 sites 目录：非 1Panel 布局
	if got := detectPanelSitesDir(confDir); got != `` {
		t.Errorf("无 sites 目录应返回空，得到 %q", got)
	}
	sites := filepath.Join(base, `sites`)
	if err := os.MkdirAll(sites, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := detectPanelSitesDir(confDir); got != sites {
		t.Errorf("应探测到 sites 目录 %q，得到 %q", sites, got)
	}
	if got := detectPanelSitesDir(``); got != `` {
		t.Errorf("空配置目录应返回空，得到 %q", got)
	}
}

func TestHostToLogical(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("断言 POSIX 路径输出形态（目标环境 Linux），Windows 下跳过")
	}
	mounts := []servicemgrdata.MountInfo{
		{Type: `bind`, Source: `/vdb/1panel/www`, Destination: `/www`},
		{Type: `bind`, Source: `/vdb/1panel/www/conf.d`, Destination: `/usr/local/openresty/nginx/conf/conf.d`},
	}
	got := hostToLogical(mounts, `/vdb/1panel/www/sites/a.com/proxy`)
	if got != `/www/sites/a.com/proxy` {
		t.Errorf("宿主机路径应按最长前缀映射回逻辑路径，得到 %q", got)
	}
	if got := hostToLogical(mounts, `/etc/other`); got != `` {
		t.Errorf("无挂载覆盖应返回空，得到 %q", got)
	}
}

func TestPanelSnippetPathOf(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("断言 POSIX 路径输出形态（目标环境 Linux），Windows 下跳过")
	}
	target := &Target{
		Kind:              KindOpenResty,
		ConfDir:           `/www/conf.d`,
		PanelSitesDir:     `/vdb/1panel/www/sites`,
		PanelSitesLogical: `/www/sites`,
	}
	proxy := &proxydata.ReverseProxy{Name: `harness`, Domain: `harness.dev.liumou.site`}
	want := `/vdb/1panel/www/sites/harness.dev.liumou.site/proxy/harness.conf`
	if got := panelSnippetPathOf(target, proxy); got != want {
		t.Errorf("panelSnippetPathOf = %q，期望 %q", got, want)
	}
	// 非 1Panel 布局返回空
	if got := panelSnippetPathOf(&Target{Kind: KindNginx, ConfDir: `/etc/nginx/conf.d`}, proxy); got != `` {
		t.Errorf("非 1Panel 布局应返回空，得到 %q", got)
	}
}
