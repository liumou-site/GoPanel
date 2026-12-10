package webserver

// webserver_test.go 落盘目标键解析与 1Panel 布局探测的纯逻辑单测。

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
)

func TestParseKey(t *testing.T) {
	cases := []struct {
		key       string
		kind      string
		runMode   servicemgrdata.RunMode
		container string
	}{
		{`nginx@native`, `nginx`, servicemgrdata.ModeNative, ``},
		{`openresty@docker:abc123`, `openresty`, servicemgrdata.ModeDocker, `abc123`},
		{`nginx`, `nginx`, ``, ``},
	}
	for _, c := range cases {
		kind, runMode, container := ParseKey(c.key)
		if strings.Compare(kind, c.kind) != 0 || runMode != c.runMode || strings.Compare(container, c.container) != 0 {
			t.Errorf("ParseKey(%q) = (%q,%q,%q)，期望 (%q,%q,%q)",
				c.key, kind, runMode, container, c.kind, c.runMode, c.container)
		}
	}
}

func TestTargetKeyRoundTrip(t *testing.T) {
	native := &Target{Kind: KindNginx, RunMode: servicemgrdata.ModeNative}
	if strings.Compare(native.TargetKey(), `nginx@native`) != 0 {
		t.Fatalf("native TargetKey = %q", native.TargetKey())
	}
	docker := &Target{Kind: KindOpenResty, RunMode: servicemgrdata.ModeDocker, Container: `openresty`, ContainerID: `abc123`}
	if strings.Compare(docker.TargetKey(), `openresty@docker:abc123`) != 0 {
		t.Fatalf("docker TargetKey = %q", docker.TargetKey())
	}
}

func TestTargetKeyUsesContainerID(t *testing.T) {
	// 键只认容器 ID：跨引擎同名容器不会冲突
	docker := &Target{Kind: KindCaddy, RunMode: servicemgrdata.ModeDocker, Container: `caddy`, ContainerID: `abc123`}
	if strings.Compare(docker.TargetKey(), `caddy@docker:abc123`) != 0 {
		t.Fatalf("docker TargetKey 应使用容器 ID: %q", docker.TargetKey())
	}
	// 未探测到容器实例时容器段为空（解析按默认实例），不回退容器名
	noInstance := &Target{Kind: KindCaddy, RunMode: servicemgrdata.ModeDocker}
	if strings.Compare(noInstance.TargetKey(), `caddy@docker:`) != 0 {
		t.Fatalf("无实例目标键应为空容器段: %q", noInstance.TargetKey())
	}
}

func TestHostNetworkAndJoinWarnings(t *testing.T) {
	native := &Target{RunMode: servicemgrdata.ModeNative}
	if !native.HostNetwork() {
		t.Fatal("native 应视为 host 网络")
	}
	bridge := &Target{RunMode: servicemgrdata.ModeDocker, NetworkMode: `bridge`}
	if bridge.HostNetwork() {
		t.Fatal("bridge 容器不应视为 host 网络")
	}
	host := &Target{RunMode: servicemgrdata.ModeDocker, NetworkMode: `host`}
	if !host.HostNetwork() {
		t.Fatal("host 容器应视为 host 网络")
	}
	if got := joinWarnings(``, `a`, ` `, `b`); strings.Compare(got, `a；b`) != 0 {
		t.Fatalf("joinWarnings 应去空拼接: %q", got)
	}
}

func TestDetectPanelSitesDir(t *testing.T) {
	base := t.TempDir()
	confDir := filepath.Join(base, `conf.d`)
	if err := os.MkdirAll(confDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// 无 sites 目录：非 1Panel 布局
	if got := detectPanelSitesDir(confDir); strings.Compare(got, ``) != 0 {
		t.Errorf("无 sites 目录应返回空，得到 %q", got)
	}
	sites := filepath.Join(base, `sites`)
	if err := os.MkdirAll(sites, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := detectPanelSitesDir(confDir); strings.Compare(got, sites) != 0 {
		t.Errorf("应探测到 sites 目录 %q，得到 %q", sites, got)
	}
	if got := detectPanelSitesDir(``); strings.Compare(got, ``) != 0 {
		t.Errorf("空配置目录应返回空，得到 %q", got)
	}
}

func TestHostToLogical(t *testing.T) {
	if strings.Compare(runtime.GOOS, "windows") == 0 {
		t.Skip("断言 POSIX 路径输出形态（目标环境 Linux），Windows 下跳过")
	}
	mounts := []servicemgrdata.MountInfo{
		{Type: `bind`, Source: `/vdb/1panel/www`, Destination: `/www`},
		{Type: `bind`, Source: `/vdb/1panel/www/conf.d`, Destination: `/usr/local/openresty/nginx/conf/conf.d`},
	}
	got := hostToLogical(mounts, `/vdb/1panel/www/sites/a.com/proxy`)
	if strings.Compare(got, `/www/sites/a.com/proxy`) != 0 {
		t.Errorf("宿主机路径应按最长前缀映射回逻辑路径，得到 %q", got)
	}
	if got := hostToLogical(mounts, `/etc/other`); strings.Compare(got, ``) != 0 {
		t.Errorf("无挂载覆盖应返回空，得到 %q", got)
	}
}

func TestPanelSnippetPathOf(t *testing.T) {
	if strings.Compare(runtime.GOOS, "windows") == 0 {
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
	if got := panelSnippetPathOf(target, proxy); strings.Compare(got, want) != 0 {
		t.Errorf("panelSnippetPathOf = %q，期望 %q", got, want)
	}
	// 非 1Panel 布局返回空
	if got := panelSnippetPathOf(&Target{Kind: KindNginx, ConfDir: `/etc/nginx/conf.d`}, proxy); strings.Compare(got, ``) != 0 {
		t.Errorf("非 1Panel 布局应返回空，得到 %q", got)
	}
}

func TestRenderTargetOfKeepsDockerContext(t *testing.T) {
	mounts := []servicemgrdata.MountInfo{
		{Type: `bind`, Source: `/host/www`, Destination: `/srv/www`},
	}
	target := &Target{
		Kind: KindCaddy, RunMode: servicemgrdata.ModeDocker, ConfDir: `/host/caddy`,
		Container: `caddy`, Mounts: mounts,
	}
	got := RenderTargetOf(target)
	if got.RunMode != servicemgrdata.ModeDocker {
		t.Errorf("RunMode 应为 docker，得到 %q", got.RunMode)
	}
	if len(got.Mounts) != 1 || strings.Compare(got.Mounts[0].Destination, `/srv/www`) != 0 {
		t.Errorf("Mounts 应透传给渲染层，得到 %+v", got.Mounts)
	}
}
