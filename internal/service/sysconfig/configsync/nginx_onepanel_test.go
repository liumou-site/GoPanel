// nginx_onepanel_test.go 1Panel 站点布局渲染的单测：
// 反代 location 拆为 sites/<主域名>/proxy/<站点>.conf 片段（1Panel 标准代理头），
// 主文件经 include 引入；多后端 upstream 组留主文件；静态站无片段。
package configsync

import (
	"runtime"
	"strings"
	"testing"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
)

// svc 渲染测试共用实例（渲染为无状态纯逻辑）
var svc = &ConfigSyncService{}

func TestPanelSiteName(t *testing.T) {
	cases := []struct {
		domain, name, want string
	}{
		{"a.com,b.com", `site1`, `a.com`},
		{"  a.com b.com ", `site1`, `a.com`},
		{"", `my site`, `my_site`},
		{"", "", `proxy`},
	}
	for _, c := range cases {
		if got := panelSiteName(&proxydata.ReverseProxy{Domain: c.domain, Name: c.name}); strings.Compare(got, c.want) != 0 {
			t.Errorf("panelSiteName(%q,%q) = %q, 期望 %q", c.domain, c.name, got, c.want)
		}
	}
}

func TestRenderNginxPanelReverseSite(t *testing.T) {
	if strings.Compare(runtime.GOOS, "windows") == 0 {
		t.Skip("断言 POSIX 路径输出形态（目标环境 Linux），Windows 下跳过")
	}
	target := RenderTarget{
		Kind:         `openresty`,
		ConfDir:      `/www/conf.d`,
		SitesDir:     `/vdb/1panel/www/sites`,
		SitesLogical: `/www/sites`,
	}
	proxy := &proxydata.ReverseProxy{
		Name:       `harness`,
		Type:       proxydata.SiteTypeReverse,
		Domain:     `harness.dev.liumou.site`,
		Path:       `/`,
		ListenPort: 80,
		Status:     `enabled`,
	}
	main, snippet, err := svc.renderNginxReverseFiles(proxy, []string{"127.0.0.1:3080"}, target)
	if err != nil {
		t.Fatal(err)
	}
	// 主文件：server 块经 include 引入片段目录（容器内逻辑路径），不再内联 proxy_pass
	for _, want := range []string{
		`server_name harness.dev.liumou.site;`,
		"include /www/sites/harness.dev.liumou.site/proxy/harness.conf;",
	} {
		if !strings.Contains(main, want) {
			t.Errorf("1Panel 布局主文件缺少 %q，输出:\n%s", want, main)
		}
	}
	if strings.Contains(main, `proxy_pass`) {
		t.Errorf("1Panel 布局主文件不应内联 proxy_pass，输出:\n%s", main)
	}
	// 片段：1Panel 格式 location + 标准代理头（含 WebSocket / 协议透传）
	if snippet == nil {
		t.Fatal("1Panel 布局反代站应产出片段文件")
	}
	if strings.Compare(snippet.Path, `/vdb/1panel/www/sites/harness.dev.liumou.site/proxy/harness.conf`) != 0 {
		t.Errorf("片段路径 = %q", snippet.Path)
	}
	for _, want := range []string{
		`location ^~ / {`,
		`proxy_pass http://127.0.0.1:3080;`,
		"proxy_set_header Host $host;",
		"proxy_set_header X-Real-IP $remote_addr;",
		"proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;",
		"proxy_set_header Upgrade $http_upgrade;",
		"proxy_set_header Connection $http_connection;",
		"proxy_set_header X-Forwarded-Proto $scheme;",
		"proxy_set_header X-Forwarded-Port $server_port;",
		`proxy_http_version 1.1;`,
	} {
		if !strings.Contains(snippet.Content, want) {
			t.Errorf("反代片段缺少 %q，输出:\n%s", want, snippet.Content)
		}
	}
}

func TestRenderNginxPanelMultiDial(t *testing.T) {
	target := RenderTarget{
		Kind:         `nginx`,
		ConfDir:      `/etc/nginx/conf.d`,
		SitesDir:     `/etc/nginx/sites`,
		SitesLogical: `/etc/nginx/sites`,
	}
	proxy := &proxydata.ReverseProxy{
		Name:        `app`,
		Type:        proxydata.SiteTypeReverse,
		Domain:      `app.example.com`,
		Path:        `/`,
		ListenPort:  80,
		LoadBalance: `least_conn`,
		Status:      `enabled`,
	}
	main, snippet, err := svc.renderNginxReverseFiles(proxy, []string{"10.0.0.1:8081", "10.0.0.2:8081"}, target)
	if err != nil {
		t.Fatal(err)
	}
	// 多后端：upstream 组留在主文件（http 上下文），片段引用组名
	if !strings.Contains(main, "upstream app_backend {") || !strings.Contains(main, "\tleast_conn;\n") {
		t.Errorf("主文件应包含 upstream 组与负载均衡策略，输出:\n%s", main)
	}
	if !strings.Contains(snippet.Content, "proxy_pass http://app_backend;") {
		t.Errorf("片段应引用 upstream 组，输出:\n%s", snippet.Content)
	}
}

func TestRenderNginxPanelSubSite(t *testing.T) {
	target := RenderTarget{Kind: `openresty`, ConfDir: `/www/conf.d`, SitesDir: `/www/sites`, SitesLogical: `/www/sites`}
	main, snippet, err := svc.renderNginxReverseFiles(&proxydata.ReverseProxy{
		Name: `api`, Type: proxydata.SiteTypeSub, Domain: `a.com`, Path: `/api`,
		ListenPort: 80, Status: `enabled`,
	}, []string{"127.0.0.1:9001"}, target)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(snippet.Content, "location ^~ /api {") {
		t.Errorf("子网站片段应带路径前缀，输出:\n%s", snippet.Content)
	}
	if !strings.Contains(main, "include /www/sites/a.com/proxy/api.conf;") {
		t.Errorf("子网站主文件应 include 片段目录，输出:\n%s", main)
	}
}

func TestRenderNginxPanelStaticNoSnippet(t *testing.T) {
	target := RenderTarget{Kind: `openresty`, ConfDir: `/www/conf.d`, SitesDir: `/www/sites`, SitesLogical: `/www/sites`}
	out, snippet, err := svc.renderNginx(&proxydata.ReverseProxy{
		Name: `web`, Type: proxydata.SiteTypeStatic, Domain: `b.com`,
		ListenPort: 80, SiteDir: `/www/sites/b.com/index`, Status: `enabled`,
	}, target)
	if err != nil {
		t.Fatal(err)
	}
	if snippet != nil {
		t.Fatalf("静态站不应产出片段，得到 %q", snippet.Path)
	}
	if !strings.Contains(out, `root /www/sites/b.com/index;`) {
		t.Errorf("静态站主文件应包含 root，输出:\n%s", out)
	}
}

func TestPanelSnippetPath(t *testing.T) {
	if strings.Compare(runtime.GOOS, "windows") == 0 {
		t.Skip("断言 POSIX 路径输出形态（目标环境 Linux），Windows 下跳过")
	}
	target := RenderTarget{Kind: `nginx`, ConfDir: `/etc/nginx/conf.d`, SitesDir: `/etc/nginx/sites`}
	path := PanelSnippetPath(target, &proxydata.ReverseProxy{Name: `my site`, Domain: `a.com,b.com`})
	if strings.Compare(path, `/etc/nginx/sites/a.com/proxy/my_site.conf`) != 0 {
		t.Errorf("PanelSnippetPath = %q", path)
	}
	// 非 1Panel 布局返回空
	if got := PanelSnippetPath(RenderTarget{Kind: `nginx`}, &proxydata.ReverseProxy{Name: `x`}); strings.Compare(got, ``) != 0 {
		t.Errorf("非 1Panel 布局应返回空，得到 %q", got)
	}
}

func TestRenderNginxPanelFallbackPass(t *testing.T) {
	// 无后端：proxy_pass 回退本机监听端口，保证配置结构完整
	out := renderNginxPanelSnippet(&proxydata.ReverseProxy{
		Name: `x`, Type: proxydata.SiteTypeReverse, Domain: `x.com`,
		Path: `/`, ListenPort: 8080, Status: `enabled`,
	}, nil)
	if !strings.Contains(out, "proxy_pass http://127.0.0.1:8080;") {
		t.Errorf("无后端应回退本机监听端口，输出:\n%s", out)
	}
}
