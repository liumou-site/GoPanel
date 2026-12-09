package configsync

import (
	"strings"
	"testing"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
)

func TestRenderNginxStatic(t *testing.T) {
	s := &ConfigSyncService{}
	out, err := s.RenderFor(&proxydata.ReverseProxy{
		Name:       "my-static",
		Type:       proxydata.SiteTypeStatic,
		Domain:     "static.example.com",
		ListenPort: 8081,
		SiteDir:    "/www/wwwroot/my-static",
		IndexFiles: "index.html,index.htm",
		SslEnabled: "off",
		Status:     "enabled",
	}, "nginx")
	if err != nil {
		t.Fatalf("render nginx static: %v", err)
	}
	for _, want := range []string{
		"listen 8081;",
		"server_name static.example.com;",
		"root /www/wwwroot/my-static;",
		"index index.html index.htm;",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("nginx static 渲染缺少 %q，输出:\n%s", want, out)
		}
	}
	if strings.Contains(out, "proxy_pass") {
		t.Errorf("静态网站不应渲染 proxy_pass，输出:\n%s", out)
	}
}

func TestRenderNginxStaticDefaultRoot(t *testing.T) {
	s := &ConfigSyncService{}
	out, err := s.RenderFor(&proxydata.ReverseProxy{
		Name:       "no-dir",
		Type:       proxydata.SiteTypeStatic,
		ListenPort: 8080,
		Status:     "enabled",
	}, "nginx")
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if !strings.Contains(out, "root /www/wwwroot/no-dir;") {
		t.Errorf("目录为空时应回退 /www/wwwroot/<name>，输出:\n%s", out)
	}
}

func TestRenderNginxStream(t *testing.T) {
	s := &ConfigSyncService{}
	out, err := s.RenderFor(&proxydata.ReverseProxy{
		Name:          "db-forward",
		Type:          proxydata.SiteTypeTCP,
		ListenPort:    3306,
		ProxyProtocol: "tcp",
		ProxyTarget:   "127.0.0.1:3307",
		Status:        "enabled",
	}, "nginx")
	if err != nil {
		t.Fatalf("render nginx stream: %v", err)
	}
	for _, want := range []string{
		"stream {",
		"listen 3306 tcp;",
		"proxy_pass 127.0.0.1:3307;",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("nginx stream 渲染缺少 %q，输出:\n%s", want, out)
		}
	}
}

func TestConfigFileNameByType(t *testing.T) {
	p := &proxydata.ReverseProxy{Name: "my-site"}
	if got := ConfigFileName(p, "nginx"); strings.Compare(got, "my-site.conf") != 0 {
		t.Errorf("nginx 文件名应为 my-site.conf，得到 %q", got)
	}
	if got := ConfigFileName(p, "caddy"); strings.Compare(got, "my-site.caddyfile") != 0 {
		t.Errorf("caddy 文件名应为 my-site.caddyfile，得到 %q", got)
	}
	if got := ConfigFileName(p, ""); strings.Compare(got, "my-site.caddyfile") != 0 {
		t.Errorf("空类型应回退 caddy 文件名，得到 %q", got)
	}
}

func TestRenderNginxSubSiteLocation(t *testing.T) {
	s := &ConfigSyncService{}
	out := s.renderNginxReverseSite(&proxydata.ReverseProxy{
		Name:       "blog",
		Type:       proxydata.SiteTypeSub,
		Domain:     "example.com",
		Path:       "/blog",
		ListenPort: 8080,
		Status:     "enabled",
	}, []string{"127.0.0.1:9001"}, NewRenderTarget("nginx"))
	for _, want := range []string{
		"location /blog {",
		"upstream blog_backend {",
		"server 127.0.0.1:9001;",
		"proxy_pass http://blog_backend;",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("子网站 nginx 渲染缺少 %q，输出:\n%s", want, out)
		}
	}
}

func TestRenderNginxReverseLoadBalance(t *testing.T) {
	s := &ConfigSyncService{}
	out := s.renderNginxReverseSite(&proxydata.ReverseProxy{
		Name:        "api",
		Type:        proxydata.SiteTypeReverse,
		Domain:      "api.example.com",
		Path:        "/",
		ListenPort:  8080,
		LoadBalance: "ip_hash",
		Status:      "enabled",
	}, []string{"10.0.0.1:8081", "10.0.0.2:8081"}, NewRenderTarget("nginx"))
	if !strings.Contains(out, "\tip_hash;\n") {
		t.Errorf("ip_hash 策略应写入 upstream 块，输出:\n%s", out)
	}
	if strings.Count(out, "server 10.0.0.") != 2 {
		t.Errorf("应渲染两个上游节点，输出:\n%s", out)
	}
}
